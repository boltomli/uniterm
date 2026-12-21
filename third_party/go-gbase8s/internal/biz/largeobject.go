// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package biz

import (
	"math"
	"sync"
	"time"

	"gitee.com/GBase8s/go-gbase8s/internal/constants"
	"gitee.com/GBase8s/go-gbase8s/internal/protocol"
	"gitee.com/GBase8s/go-gbase8s/internal/protocol/bidir"
	"gitee.com/GBase8s/go-gbase8s/internal/protocol/cs"
	"gitee.com/GBase8s/go-gbase8s/internal/transport"
	"gitee.com/GBase8s/go-gbase8s/internal/typeconv"
	"gitee.com/GBase8s/go-gbase8s/internal/util"
)

const (
	loAppend = 1
	loWrOnly = 2
	loRdOnly = 4
	loRdWr   = 8
)

// maxLoTransferSize 是单次 LO_READ/LO_WRITE 能表达的长度上限：协议里这个字段是int32。
var maxLoTransferSize int64 = int64(math.MaxInt32)

// checkLoTransferSize 校验 LO 传输长度是否在协议可表达范围内。只拒绝异常输入，
// 常规大小的对象不受影响；负数在 lo_stat 里不可能合法出现，一并拦下。
func checkLoTransferSize(op string, n int64) error {
	if n < 0 || n > maxLoTransferSize {
		return util.NewErrorf(op, util.KindInvalidArg,
			"large object size %d is out of the transferable range [0, %d]", n, maxLoTransferSize)
	}
	return nil
}

// LoMap 被所有连接共享，必须加锁：并发读写 map 是 runtime fatal error，无法 recover。
var (
	LoMap   = make(map[string]uint32)
	loMapMu sync.RWMutex
)

type LargeObject struct {
	executor PipeExecutor
	loc      *time.Location
}

func NewLargeObject(conn transport.Transport) *LargeObject {
	return &LargeObject{
		executor: NewPipeline(conn),
		loc:      conn.Location(),
	}
}

func (lo *LargeObject) HandleWriteData(param string) ([]byte, error) {
	// 在创建 LO 之前先卡长度：超限直接报错，不会在服务端留下待回收的对象。
	if err := checkLoTransferSize("lo_write", int64(len(param))); err != nil {
		return nil, err
	}
	handerCreateID, err := lo.handerID(constants.LO_CREATE)
	if err != nil {
		return nil, err
	}
	lofd, data, err := lo.createLoSpec(handerCreateID)
	if err != nil {
		return nil, err
	}

	err = lo.writeLo(lofd, constants.LO_WRITE, param)
	if err != nil {
		lo.closeLoQuietly(lofd) // 写失败也要释放 lofd，避免泄漏
		return nil, err
	}

	handerCloseID, err := lo.handerID(constants.LO_CLOSE)
	if err != nil {
		return nil, err
	}

	err = lo.closeLo(lofd, handerCloseID)
	return data, err
}

func (lo *LargeObject) HandleReadData(param []byte) ([]byte, error) {
	handerOpenID, err := lo.handerID(constants.LO_OPEN)
	if err != nil {
		return nil, err
	}
	lofd, err := lo.openLoSpec(handerOpenID, param)
	if err != nil {
		return nil, err
	}

	handerStatID, err := lo.handerID(constants.LO_STAT)
	if err != nil {
		lo.closeLoQuietly(lofd)
		return nil, err
	}
	respData, err := lo.statLoSpec(handerStatID, lofd)
	if err != nil {
		lo.closeLoQuietly(lofd)
		return nil, err
	}

	// respData must be 644 len
	var arr10 [10]byte
	copy(arr10[:], respData[4:14])
	dlen, err := typeconv.ParseGbsInt8Bytes(arr10)
	if err != nil {
		lo.closeLoQuietly(lofd)
		return nil, err
	}
	// lo_stat 的 size 是 int64，而 LO_READ 的长度字段是 int32：不拦住则超限对象
	// 会被截成回绕后的小值，读回一个长度不对但无人报错的内容。
	if err = checkLoTransferSize("lo_read", dlen); err != nil {
		lo.closeLoQuietly(lofd)
		return nil, err
	}

	data, err := lo.readLo(lofd, constants.LO_READ, int32(dlen))
	if err != nil {
		lo.closeLoQuietly(lofd)
		return nil, err
	}

	handerCloseID, err := lo.handerID(constants.LO_CLOSE)
	if err != nil {
		return nil, err
	}

	err = lo.closeLo(lofd, handerCloseID)
	return data, err
}

func (lo *LargeObject) handerID(signature string) (uint32, error) {
	loMapMu.RLock()
	cachedID, ok := LoMap[signature]
	loMapMu.RUnlock()
	if ok {
		return cachedID, nil
	}
	op := util.Op("lo_query_handle")
	resp, err := lo.executor.Execute(
		bidir.NewGetroutine(signature),
		bidir.NewEof(),
	)
	if err != nil {
		return 0, op.Wrap(util.KindProtocol, "failed to execute query", err)
	}

	var (
		handerID uint32
		found    bool
	)
	for _, response := range resp {
		if r, ok := response.(*protocol.GetroutineResponse); ok {
			handerID = r.HandlerID
			found = true
			break
		}
	}
	if !found {
		return 0, op.Newf(util.KindTypeMismatch, "no handler id returned for signature: %s", signature)
	}
	loMapMu.Lock()
	LoMap[signature] = handerID
	loMapMu.Unlock()
	return handerID, nil
}

func (lo *LargeObject) createLoSpec(handerID uint32) (lofd int16, data []byte, err error) {
	bo := make([]byte, constants.SIZBLOB)                   // Length:  72,
	loSpec, convErr := typeconv.NewCreateLoSpec().ToBytes() //Length: 596
	op := util.Op("create_lo_spec")
	if convErr != nil {
		return 0, nil, op.Wrap(util.KindProtocol, "failed to encode lo spec", convErr)
	}
	createParam := []protocol.IdescField{
		{
			SqlType: constants.SQLSENDRECV,
			ExtInfo: protocol.DescExtInfo{ExtID: constants.XID_LO_SPEC},
		},
		{
			SqlType: constants.SQLINT,
		},
		{
			SqlType: constants.SQLSENDRECV,
			ExtInfo: protocol.DescExtInfo{ExtID: constants.XID_BLOB},
		},
	}
	createBindNum := uint16(len(createParam))
	idesc := &protocol.IdescResponse{
		FieldCnt: createBindNum,
		Fields:   createParam,
	}
	resp, err := lo.executor.Execute(
		cs.NewExfproutineMsg(handerID, createBindNum, false),
		cs.NewBindMsg([]any{loSpec, loWrOnly, bo}, idesc, lo.loc, nil),
		bidir.NewEof(),
	)
	if err != nil {
		return 0, nil, op.Wrap(util.KindProtocol, "failed to execute create_lo_spec", err)
	}

	var found bool
	for _, response := range resp {
		r, ok := response.(*protocol.FproutineResponse)
		if !ok {
			continue
		}
		for _, v := range r.Valuser {
			switch v.SqType {
			case constants.SQLINT:
				iv, ok := v.Value.(int)
				if !ok {
					return 0, nil, op.Newf(util.KindTypeMismatch, "unexpected type for lofd: %T", v.Value)
				}
				lofd = int16(iv)
				found = true
			case constants.SQLUDTVAR:
				bv, ok := v.Value.([]byte)
				if !ok {
					return 0, nil, op.Newf(util.KindTypeMismatch, "unexpected type for data: %T", v.Value)
				}
				data = bv
			}
		}
		break
	}
	if !found {
		return 0, nil, op.New(util.KindTypeMismatch, "no lofd returned in response")
	}

	return lofd, data, nil

}

func (lo *LargeObject) openLoSpec(handerID uint32, b []byte) (lofd int16, err error) {
	openParam := []protocol.IdescField{
		{
			SqlType: constants.SQLSENDRECV,
			ExtInfo: protocol.DescExtInfo{ExtID: constants.XID_BLOB},
		},
		{
			SqlType: constants.SQLINT,
		},
	}
	openBindNum := uint16(len(openParam))
	idesc := &protocol.IdescResponse{
		FieldCnt: openBindNum,
		Fields:   openParam,
	}
	op := util.Op("open_lo_spec")
	resp, err := lo.executor.Execute(
		cs.NewExfproutineMsg(handerID, openBindNum, false),
		cs.NewBindMsg([]any{b, loRdWr}, idesc, lo.loc, nil),
		bidir.NewEof(),
	)
	if err != nil {
		err = op.Wrap(util.KindProtocol, "failed to execute open_lo_spec", err)
		return
	}
	var found bool
	for _, response := range resp {
		r, ok := response.(*protocol.FproutineResponse)
		if !ok {
			continue
		}
		for _, v := range r.Valuser {
			if v.SqType != constants.SQLINT {
				continue
			}
			iv, ok := v.Value.(int)
			if !ok {
				return 0, op.Newf(util.KindTypeMismatch, "unexpected type for lofd: %T", v.Value)
			}
			lofd = int16(iv)
			found = true
		}
		break
	}
	if !found {
		return 0, op.Newf(util.KindTypeMismatch, "no lofd returned in response")
	}
	return
}

func (lo *LargeObject) statLoSpec(handerID uint32, lofd int16) (data []byte, err error) {
	statParam := []protocol.IdescField{
		{
			SqlType: constants.SQLINT,
		},
		{
			SqlType: constants.SQLSENDRECV,
			ExtInfo: protocol.DescExtInfo{ExtID: constants.XID_LO_STAT},
		},
	}
	statBindNum := uint16(len(statParam))

	idesc := &protocol.IdescResponse{
		FieldCnt: statBindNum,
		Fields:   statParam,
	}
	d, _ := typeconv.NewLoStat().ToBytes() // 644
	resp, err := lo.executor.Execute(
		cs.NewExfproutineMsg(handerID, statBindNum, false),
		cs.NewBindMsg([]any{lofd, d}, idesc, lo.loc, nil),
		bidir.NewEof(),
	)
	op := util.Op("stat_lo_spec")
	if err != nil {
		return nil, op.Wrap(util.KindProtocol, "failed to execute stat_lo_spec", err)
	}

	var found bool
	for _, response := range resp {
		r, ok := response.(*protocol.FproutineResponse)
		if !ok {
			continue
		}
		for _, v := range r.Valuser {
			if v.SqType != constants.SQLUDTVAR {
				continue
			}
			valueByte, ok := v.Value.([]byte)
			if !ok {
				return nil, op.Newf(util.KindTypeMismatch, "unexpected type for lo spec data: %T", v.Value)
			}
			data = valueByte
			found = true
		}
		break
	}
	if !found {
		return nil, op.New(util.KindTypeMismatch, "no lo spec data returned in response")
	}
	if len(data) != 644 {
		return nil, op.Newf(util.KindTypeMismatch, "unexpected lo spec size: expected 644, got %d", len(data))
	}
	return data, nil
}

func (lo *LargeObject) writeLo(lofd int16, rwtype int16, param string) (err error) {
	return lo.executor.ExecuteSimple(
		bidir.NewLodata(rwtype, lofd, []byte(param)),
		bidir.NewEof(),
	)
}

func (lo *LargeObject) readLo(lofd int16, rwtype int16, dlen int32) (data []byte, err error) {
	resp, err := lo.executor.Execute(
		bidir.NewLodataByCn(rwtype, lofd, dlen),
		bidir.NewEof(),
	)
	if err != nil {
		err = util.WrapError("read_lo", util.KindProtocol, "failed to execute read_lo", err)
		return
	}
	for _, response := range resp {
		switch r := response.(type) {
		case *protocol.LodataResponse:
			data = r.Data
		default:
			continue
		}
	}
	return
}

// closeLoQuietly 是失败路径的兜底清理：尽力关闭已拿到的 lofd。
func (lo *LargeObject) closeLoQuietly(lofd int16) {
	handerCloseID, err := lo.handerID(constants.LO_CLOSE)
	if err != nil {
		return
	}
	_ = lo.closeLo(lofd, handerCloseID)
}

func (lo *LargeObject) closeLo(lofd int16, handerID uint32) (err error) {
	closeParam := []protocol.IdescField{
		{
			SqlType: constants.SQLINT,
		},
	}
	closeBindNum := uint16(len(closeParam))
	idesc := &protocol.IdescResponse{
		FieldCnt: closeBindNum,
		Fields:   closeParam,
	}
	err = lo.executor.ExecuteSimple(
		cs.NewExfproutineMsg(handerID, closeBindNum, false),
		cs.NewBindMsg([]any{lofd}, idesc, lo.loc, nil),
		bidir.NewEof(),
	)
	return err
}
