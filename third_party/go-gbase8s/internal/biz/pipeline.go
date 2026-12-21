// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package biz

import (
	"encoding/binary"
	"sync"

	"gitee.com/GBase8s/go-gbase8s/internal/constants"
	"gitee.com/GBase8s/go-gbase8s/internal/protocol"
	"gitee.com/GBase8s/go-gbase8s/internal/protocol/bidir"
	"gitee.com/GBase8s/go-gbase8s/internal/protocol/sc"
	"gitee.com/GBase8s/go-gbase8s/internal/transport"
	"gitee.com/GBase8s/go-gbase8s/internal/util"
)

const (
	defaultPipeBufSize = 512
)

type Message interface {
	transport.PacketLoggable
	EncodeMsg() ([]byte, error)
}

type PipeExecutor interface {
	ExecuteSimple(msgs ...Message) error
	Execute(msgs ...Message) ([]interface{}, error)
}

type Pipeline struct {
	conn transport.Transport
	buf  []byte
}

// bufPool 复用 Pipeline 的发送缓冲区，减少每次 NewPipeline 都要 make 512 字节的分配
var bufPool = sync.Pool{
	New: func() interface{} {
		buf := make([]byte, 0, defaultPipeBufSize)
		return &buf
	},
}

func NewPipeline(conn transport.Transport) *Pipeline {
	buf := bufPool.Get().(*[]byte)
	return &Pipeline{
		conn: conn,
		buf:  (*buf)[:0],
	}
}

// nil slice 上 append 是合法的，只是退化为不走池化，不会 panic、不会脏读。
func (p *Pipeline) release() {
	if p.buf != nil {
		buf := p.buf[:0]
		bufPool.Put(&buf)
		p.buf = nil
	}
}

// Send 添加要发送的消息
func (p *Pipeline) Send(msgs ...Message) error {
	for i, msg := range msgs {
		if midmsg, err := msg.EncodeMsg(); err != nil {
			return util.WrapError("pipeline_send", util.KindInternal, "failed to send encode message", err)
		} else {
			p.buf = append(p.buf, midmsg...)
			transport.NewProtocolTrace().TraceSend(msg, i == 0)
		}
	}
	return nil
}

// Flush 发送所有缓冲的消息
func (p *Pipeline) Flush() error {
	if len(p.buf) == 0 {
		return nil
	}
	err := p.conn.WriteMessage(p.buf)
	if err != nil {
		return util.WrapError("pipeline_flush", util.KindIO, "failed to write message", err)
	}
	p.buf = p.buf[:0] // 清空缓冲
	return err
}

// checkHandlers 接收并处理响应（核心方法）
func (p *Pipeline) checkHandlers() ([]interface{}, error) {
	results := make([]interface{}, 0, 8)
	op := util.Op("pipeline_check_handle")
	var errRep error
	var first = true
	for {
		var isSkip bool
		sqTypeBytes, err := p.conn.ReadN(2)
		if err != nil {
			return nil, op.Wrap(util.KindIO, "failed to get protocol type", err)
		}
		sqType := constants.SQLCommandType(binary.BigEndian.Uint16(sqTypeBytes))
		var resp transport.PacketLoggable
		switch sqType {
		case constants.SQ_ERR:
			var eResp *protocol.ErrorResponse
			eResp, err = sc.NewErrorResp().DecodeMsg(p.conn)
			if eResp != nil {
				code := util.ServerCode(eResp.ErrCode)
				errRep = op.NewCodef(util.KindProtocol, code, "server response error: %s", eResp)
			}
			resp = eResp
		case constants.SQ_EOT:
			isSkip = true
			resp, err = bidir.NewEof().DecodeMsg(p.conn)
		case constants.SQ_EXIT:
			isSkip = true
			resp, err = bidir.NewExit().DecodeMsg(p.conn)
		case constants.SQ_DONE:
			resp, err = sc.NewDoneResp().DecodeMsg(p.conn)
		case constants.SQ_COST:
			resp, err = sc.NewCostResp().DecodeMsg(p.conn)
		case constants.SQ_PROTOCOLS:
			resp, err = bidir.NewProtocols().DecodeMsg(p.conn)
		case constants.SQ_IDESCRIBE:
			resp, err = sc.NewIdescribeResp().DecodeMsg(p.conn)
		case constants.SQ_DESCRIBE:
			resp, err = sc.NewDescribeResp().DecodeMsg(p.conn)
		case constants.SQ_INSERTDONE:
			resp, err = sc.NewInsertDoneResp().DecodeMsg(p.conn)
		case constants.SQ_XACTSTAT:
			resp, err = sc.NewXactstatResp().DecodeMsg(p.conn)
		case constants.SQ_GETROUTINE:
			resp, err = bidir.NewGetroutineResp().DecodeMsg(p.conn)
		case constants.SQ_FPROUTINE:
			resp, err = sc.NewFproutineResp().DecodeMsg(p.conn)
		case constants.SQ_LODATA:
			resp, err = bidir.NewLodataResp().DecodeMsg(p.conn)
		case constants.SQ_TUPLE:
			var tuples []*protocol.TupleResponse
			var tuple *protocol.TupleResponse
			for {
				tuple, err = sc.NewTupleResp().DecodeMsg(p.conn)
				if err != nil {
					return nil, op.Wrap(util.KindProtocol, "failed to decode blob response", err)
				}
				tuples = append(tuples, tuple)

				typeBytes, err := p.conn.ReadN(2)
				if err != nil {
					return nil, op.Wrap(util.KindIO, "failed to read next protocol type", err)
				}
				nextType := constants.SQLCommandType(binary.BigEndian.Uint16(typeBytes))
				if nextType != constants.SQ_TUPLE {
					p.conn.Unread(typeBytes)
					break
				}
			}
			resp = &protocol.TupleList{Tuples: tuples}
		case constants.SQ_BLOB:
			data := make([]byte, 0)
			for {
				blob, err := sc.NewBlobResp().DecodeMsg(p.conn)
				if err != nil {
					return nil, op.Wrap(util.KindProtocol, "failed to decode blob response", err)
				}
				if len(blob) == 0 {
					break
				}
				data = append(data, blob...)
				typeBytes, err := p.conn.ReadN(2)
				if err != nil {
					return nil, op.Wrap(util.KindIO, "failed to read next protocol type", err)
				}
				nextType := constants.SQLCommandType(binary.BigEndian.Uint16(typeBytes))
				if nextType != constants.SQ_BLOB {
					p.conn.Unread(typeBytes)
					break
				}
			}
			resp = &protocol.BlobResponse{
				Data:   data,
				SqType: constants.SQ_BLOB,
			}
		default:
			return nil, op.Newf(util.KindProtocol, "unknown protocol message type 0x%04x", uint16(sqType))
		}
		if err != nil {
			return nil, op.Wrap(util.KindProtocol, "failed to decode all response", err)
		}
		transport.NewProtocolTrace().TraceReceive(resp, first)
		if first {
			first = false
		}
		results = append(results, resp)
		if isSkip {
			break
		}
	}
	if errRep != nil {
		return nil, errRep
	}
	return results, nil
}

// Execute 便捷方法：发送 + 接收
func (p *Pipeline) Execute(msgs ...Message) ([]interface{}, error) {
	defer p.release()
	op := util.Op("pipeline_execute")
	if err := p.Send(msgs...); err != nil {
		return nil, op.Wrap(util.KindInternal, "failed to send messages", err)
	}
	if err := p.Flush(); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to flush messages", err)
	}

	results, err := p.checkHandlers()
	if err != nil {
		return nil, util.MarkSent(op.Wrap(util.KindProtocol, "failed to expect responses", err))
	}
	return results, nil
}

func (p *Pipeline) ExecuteSimple(msgs ...Message) error {
	_, err := p.Execute(msgs...)
	return err
}
