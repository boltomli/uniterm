// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package cs

import (
	"gitee.com/GBase8s/go-gbase8s/internal/constants"
	"gitee.com/GBase8s/go-gbase8s/internal/protocol"
)

type ndescribeMessage struct {
	protocol.BaseMessage
}

func NewNdescribeMsg() *ndescribeMessage {
	return &ndescribeMessage{BaseMessage: protocol.BaseMessage{SQType: constants.SQ_NDESCRIBE}}
}

type wantdoneMessage struct {
	protocol.BaseMessage
}

func NewWantdoneMsg() *wantdoneMessage {
	return &wantdoneMessage{BaseMessage: protocol.BaseMessage{SQType: constants.SQ_WANTDONE}}
}

type executeMessage struct {
	protocol.BaseMessage
}

func NewExecuteMsg() *executeMessage {
	return &executeMessage{BaseMessage: protocol.BaseMessage{SQType: constants.SQ_EXECUTE}}
}

type releaseMessage struct {
	protocol.BaseMessage
}

func NewReleaseMsg() *releaseMessage {
	return &releaseMessage{BaseMessage: protocol.BaseMessage{SQType: constants.SQ_RELEASE}}
}

type closeMessage struct {
	protocol.BaseMessage
}

func NewCloseMsg() *closeMessage {
	return &closeMessage{BaseMessage: protocol.BaseMessage{SQType: constants.SQ_CLOSE}}
}

type cidescribeMessage struct {
	protocol.BaseMessage
}

func NewCidescribeMsg() *cidescribeMessage {
	return &cidescribeMessage{BaseMessage: protocol.BaseMessage{SQType: constants.SQ_CIDESCRIBE}}
}

type openMessage struct {
	protocol.BaseMessage
}

func NewOpenMsg() *openMessage {
	return &openMessage{BaseMessage: protocol.BaseMessage{SQType: constants.SQ_OPEN}}
}

type beginMessage struct {
	protocol.BaseMessage
}

func NewBeginMsg() *beginMessage {
	return &beginMessage{BaseMessage: protocol.BaseMessage{SQType: constants.SQ_BEGIN}}
}

type cmmtworkMessage struct {
	protocol.BaseMessage
}

func NewCmmtworkMsg() *cmmtworkMessage {
	return &cmmtworkMessage{BaseMessage: protocol.BaseMessage{SQType: constants.SQ_CMMTWORK}}
}

type exselectMessage struct {
	protocol.BaseMessage
}

func NewExselectMsg() *exselectMessage {
	return &exselectMessage{BaseMessage: protocol.BaseMessage{SQType: constants.SQ_EXSELECT}}
}
