// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package gbase8s

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"gitee.com/GBase8s/go-gbase8s/internal/biz"
	"gitee.com/GBase8s/go-gbase8s/internal/protocol"
	"gitee.com/GBase8s/go-gbase8s/internal/protocol/asf"
	"gitee.com/GBase8s/go-gbase8s/internal/transport"
	"gitee.com/GBase8s/go-gbase8s/internal/util"
)

const (
	defaultNetwork   = "tcp"
	defaultKeepAlive = 30 * time.Second
)

var (
	_ driver.SessionResetter = (*connection)(nil)
	_ driver.Validator       = (*connection)(nil)
	_ driver.ExecerContext   = (*connection)(nil)
	_ driver.Pinger          = (*connection)(nil)

	connASFHandle = func(c *connection) error {
		pf := asf.PF{
			Name:    c.cfg.User,
			Pwd:     c.cfg.Passwd,
			SrvName: c.cfg.GbasedbtServer,
			DBName:  c.cfg.DBName,
			Params:  c.cfg.Params,
		}
		return biz.NewASF(c, pf).Handle()
	}

	connHandshake = func(c *connection) error {
		return biz.NewHandshake(c).Handle()
	}

	connDBOpen = func(c *connection, db string) error {
		return biz.NewDBOpen(c).Handle(db)
	}

	connPing = func(c *connection) error {
		return biz.NewPing(c).Handle()
	}

	connBegin = func(c *connection) error {
		return biz.NewBegin(c).Handle()
	}

	connPrepare = func(c *connection, query string) (*protocol.DescResponse, *protocol.IdescResponse, error) {
		return biz.NewPrepare(c).Handle(query)
	}

	connRawExecute = func(c *connection, query string) (int64, int64, error) {
		return biz.NewRawExecute(c).Handle(query)
	}

	connExits = func(c *connection) error {
		return biz.NewExits(c).Handle()
	}

	validSqlMode = map[string]struct{}{
		"gbase":  {},
		"oracle": {},
		"mysql":  {},
	}
)

type atomicErr struct {
	v atomic.Value
}

type errHolder struct {
	err error
}

func (ae *atomicErr) Set(err error) {
	ae.v.Store(errHolder{err: err})
}
func (ae *atomicErr) Value() error {
	if h, ok := ae.v.Load().(errHolder); ok {
		return h.err
	}
	return nil
}

type connection struct {
	cfg *Config
	transport.Transport
	watcher    chan<- context.Context
	watching   bool
	watchDepth int
	finished   chan<- struct{}
	closech    chan struct{}
	closed     atomic.Bool
	canceled   atomicErr
}

func newConnection(connector *connector) *connection {
	return &connection{
		cfg:     connector.cfg,
		closech: make(chan struct{}),
	}
}

func (c *connection) Close() (err error) {
	if !c.closed.Load() {
		err = connExits(c)
	}
	c.discard()
	return err
}

func (c *connection) Ping(ctx context.Context) (err error) {
	if c.closed.Load() {
		return driver.ErrBadConn
	}

	if err = c.watchContext(ctx); err != nil {
		return
	}
	defer c.stopWatching()

	// Ping 内部是一条真实的 SELECT 往返，失败同样可能把连接读到失步；
	// 与 Exec/Prepare 等入口统一走 markBadConn，网络/流内解码失败交给
	// database/sql 淘汰，不能回池。服务端正常应答的业务错误不烧连接。
	if err = connPing(c); err != nil {
		return c.markBadConn(err)
	}
	return nil
}

func (c *connection) Prepare(query string) (driver.Stmt, error) {
	if c.closed.Load() {
		return nil, driver.ErrBadConn
	}

	resp, iresp, err := connPrepare(c, query)
	if err != nil {
		c.releaseFailedStmt(resp, err)
		return nil, c.markBadConn(err)
	}

	stmt := &stmt{
		conn:     c,
		desc:     resp,
		idesc:    iresp,
		stmtID:   resp.StmtID,
		paramNum: int(resp.BindNum),
	}
	return stmt, nil
}

func (c *connection) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	if err := c.watchContext(ctx); err != nil {
		return nil, err
	}

	stmt, err := c.Prepare(query)
	c.stopWatching()
	if err != nil {
		return nil, err
	}

	select {
	case <-ctx.Done():
		stmt.Close()
		return nil, ctx.Err()
	default:
	}
	return stmt, nil
}

func (c *connection) Begin() (driver.Tx, error) {
	return c.beginWithOptions(driver.TxOptions{})
}

func (c *connection) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	if c.closed.Load() {
		return nil, driver.ErrBadConn
	}

	if err := c.watchContext(ctx); err != nil {
		return nil, err
	}
	defer c.stopWatching()

	return c.beginWithOptions(opts)
}

// beginWithOptions 开启事务并下发只读/隔离级别选项；
func (c *connection) beginWithOptions(opts driver.TxOptions) (driver.Tx, error) {
	if c.closed.Load() {
		return nil, driver.ErrBadConn
	}

	txSQL, err := planTx(opts.ReadOnly, sql.IsolationLevel(opts.Isolation))
	if err != nil {
		return nil, err
	}

	if err := connBegin(c); err != nil {
		return nil, c.markBadConn(err)
	}

	// 下发失败时回滚事务，避免残留半开事务。
	fail := func(err error) (driver.Tx, error) {
		if _, _, rollbackErr := connRawExecute(c, "ROLLBACK WORK"); rollbackErr != nil {
			c.discard()
			return nil, fmt.Errorf("%w (rollback also failed: %v)", err, rollbackErr)
		}
		return nil, c.markBadConn(err)
	}

	if txSQL != "" {
		if _, _, err := connRawExecute(c, txSQL); err != nil {
			return fail(fmt.Errorf("gbase8s: %s: %w", txSQL, err))
		}
	}

	return &tx{conn: c}, nil
}

func (c *connection) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	dargs, err := namedValueToValue(args)
	if err != nil {
		return nil, err
	}

	if err := c.watchContext(ctx); err != nil {
		return nil, err
	}
	defer c.stopWatching()

	return c.Exec(query, dargs)

}

func (c *connection) Exec(query string, args []driver.Value) (driver.Result, error) {
	if c.closed.Load() {
		return nil, driver.ErrBadConn
	}
	if len(args) != 0 {
		return nil, driver.ErrSkip
	}

	affectedRow, insertId, err := connRawExecute(c, query)
	if err != nil {
		return nil, c.markBadConnNoReplay(err)
	}

	result := result{
		affectedRow: affectedRow,
		insertId:    insertId,
	}
	return &result, nil
}

func (c *connection) exec(query string) error {
	if c.closed.Load() {
		return driver.ErrBadConn
	}

	_, _, err := connRawExecute(c, query)
	return c.markBadConn(err)
}
func (c *connection) Query(query string, args []driver.Value) (driver.Rows, error) {
	return nil, driver.ErrSkip
}

func (c *connection) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	return nil, driver.ErrSkip
}

func (c *connection) ResetSession(ctx context.Context) error {
	if c.closed.Load() {
		return ErrInvalidConn
	}
	return nil
}

func (c *connection) IsValid() bool {
	return !c.closed.Load() && !c.IsClosed()
}

func (c *connection) connectWithContext(ctx context.Context) error {
	tmctx := ctx
	if c.cfg.Timeout > 0 {
		var cancel context.CancelFunc
		tmctx, cancel = context.WithTimeout(ctx, c.cfg.Timeout)
		defer cancel()
	}

	// wiretrace 会把包括 ASF 登录包在内的原始字节转储到 stdout，密码会以明文出现，
	// 因此把密码作为需抹除的字节序列传入，仅在开启 wiretrace 且密码非空时生效。
	var wireRedact [][]byte
	if c.cfg.WireTrace && c.cfg.Passwd != "" {
		wireRedact = [][]byte{[]byte(c.cfg.Passwd)}
	}

	t, err := transport.Dial(tmctx, defaultNetwork, c.cfg.Addr, transport.Options{
		KeepAlive:    defaultKeepAlive,
		TLSConfig:    c.cfg.effectiveTLSConfig(), // nil 表示明文；onsocssl 在 resolveTLS 中已确定
		WireTrace:    c.cfg.WireTrace,
		WireRedact:   wireRedact,
		ReadTimeout:  c.cfg.ReadTimeout,
		WriteTimeout: c.cfg.WriteTimeout,
		Location:     c.cfg.Loc,
	})
	if err != nil {
		return fmt.Errorf("connect database at %s failed: %w", c.cfg.Addr, err)
	}

	c.Transport = t

	c.startCancelWatcher()
	if err := c.watchContext(tmctx); err != nil {
		c.discard()
		return err
	}
	defer c.stopWatching() // 新增：用defer，确保函数任何返回路径都会清理watching状态

	if err = connASFHandle(c); err != nil {
		c.discard()
		return fmt.Errorf("authentication failed: %w", util.PublicError(err))
	}

	if err = connHandshake(c); err != nil {
		c.discard()
		return fmt.Errorf("handshake failed: %w", util.PublicError(err))
	}

	if err = connDBOpen(c, c.cfg.DBName); err != nil {
		c.discard()
		return fmt.Errorf("open database %q failed: %w", c.cfg.DBName, util.PublicError(err))
	}

	if err := c.applySessionSettings(); err != nil {
		return err
	}
	return nil
}

func (c *connection) applySessionSettings() error {
	if c.cfg.Sqlmode != "" {
		mode := strings.ToLower(c.cfg.Sqlmode)
		if _, ok := validSqlMode[mode]; !ok {
			c.discard()
			return fmt.Errorf("invalid sqlmode %q", c.cfg.Sqlmode)
		}
		// 默认模式即服务端默认模式，接受但不发语句，默认路径行为与以前一致
		if mode != defaultSqlmode {
			if err := c.exec(fmt.Sprintf("SET ENVIRONMENT sqlmode '%s'", mode)); err != nil {
				c.Close()
				return fmt.Errorf("set sqlmode %q failed: %w", mode, err)
			}
		}
	}

	if c.cfg.Isolation != sql.LevelDefault {
		stmt, serr := sessionStatement(sqlModeOf(c.cfg.Sqlmode), c.cfg.Isolation)
		if serr == nil {
			serr = c.exec(stmt)
		}
		if serr != nil {
			c.Close()
			return fmt.Errorf("set isolation %q failed: %w", IsolationName(c.cfg.Isolation), serr)
		}
	}

	if c.cfg.LockModeWait > 0 {
		if err := c.exec(fmt.Sprintf("SET LOCK MODE TO WAIT %d", c.cfg.LockModeWait)); err != nil {
			c.Close()
			return fmt.Errorf("set lock mode failed: %w", err)
		}
	}

	return nil
}

func (c *connection) markBadConn(err error) error {
	if err == nil {
		return nil
	}
	if code, ok := util.ServerCodeOf(err); ok {
		if util.IsBadConnCode(code) {
			return driver.ErrBadConn
		}
		return util.PublicError(err)
	}
	if util.IsDesyncError(err) {
		return driver.ErrBadConn
	}
	var driverErr *util.DriverError
	if errors.As(err, &driverErr) {
		return util.PublicError(err)
	}
	return err
}

// markBadConnNoReplay 是数据语句入口（stmt.Exec/query、conn.Exec、rows.Next）专用
// Ping/Prepare/事务控制/建连语句不在重放危害面内，继续用 markBadConn。
func (c *connection) markBadConnNoReplay(err error) error {
	if err == nil {
		return nil
	}
	if !util.WasSent(err) {
		return c.markBadConn(err)
	}
	if code, ok := util.ServerCodeOf(err); ok {
		if util.IsBadConnCode(code) {
			c.discard()
			return util.PublicError(err)
		}
		return c.markBadConn(err)
	}
	if util.IsDesyncError(err) {
		c.discard()
		return util.PublicError(err)
	}
	return c.markBadConn(err)
}

func (c *connection) releaseFailedStmt(resp *protocol.DescResponse, err error) {
	if resp == nil || resp.StmtID == 0 || c.closed.Load() {
		return
	}
	code, ok := util.ServerCodeOf(err)
	if !ok || util.IsBadConnCode(code) {
		return
	}
	if rerr := stmtRelease(c, resp.StmtID); rerr != nil {
		if _, hasCode := util.ServerCodeOf(rerr); !hasCode {
			c.discard()
		}
	}
}

func (c *connection) closedErr() error {
	if c.closed.Load() {
		if err := c.canceled.Value(); err != nil {
			return err
		}
		return ErrInvalidConn
	}
	return nil
}

func (c *connection) discard() {
	if c.closed.Swap(true) {
		return
	}

	if c.closech != nil {
		close(c.closech)
	}

	t := c.Transport
	if t == nil {
		return
	}
	t.Close()
}

func (c *connection) cancel(err error) {
	c.canceled.Set(err)
	c.discard()
}

func (c *connection) stopWatching() {
	if c.watchDepth > 0 {
		c.watchDepth--
		return
	}
	if !c.watching || c.finished == nil {
		return
	}
	select {
	case c.finished <- struct{}{}:
		c.watching = false
	case <-c.closech:
	}
}

func (c *connection) watchContext(ctx context.Context) error {
	if c.watching {
		// Rows 或其他操作已持有 watcher；嵌套调用不覆盖、不杀连接，
		// 当前操作继承外层 ctx 的超时/取消保护。
		c.watchDepth++
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if ctx.Done() == nil {
		return nil
	}
	if c.watcher == nil {
		return nil
	}
	c.watching = true
	c.watcher <- ctx
	return nil
}

func (c *connection) startCancelWatcher() {
	watcher := make(chan context.Context, 1)
	c.watcher = watcher
	finished := make(chan struct{})
	c.finished = finished
	go func() {
		for {
			var ctx context.Context
			select {
			case ctx = <-watcher:
			case <-c.closech:
				return
			}

			select {
			case <-ctx.Done():
				c.cancel(ctx.Err())
			case <-finished:
			case <-c.closech:
				return
			}
		}
	}()
}
