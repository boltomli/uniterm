// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package protocol

import (
	"fmt"

	"gitee.com/GBase8s/go-gbase8s/internal/constants"
	"gitee.com/GBase8s/go-gbase8s/internal/transport"
	"gitee.com/GBase8s/go-gbase8s/internal/typeconv"
	"gitee.com/GBase8s/go-gbase8s/internal/util"
)

type ProtocolsResponse struct {
	SqType constants.SQLCommandType
	Len    uint16
	Data   []byte
}

func (p *ProtocolsResponse) PacketAttributes() (string, []transport.PacketAttribute) {
	return p.SqType.String(), []transport.PacketAttribute{
		{Key: "Len", Value: p.Len},
		{Key: "Data", Value: p.Data},
	}
}

type GetroutineResponse struct {
	SqType    constants.SQLCommandType
	HandlerID uint32
}

func (g *GetroutineResponse) PacketAttributes() (string, []transport.PacketAttribute) {
	return g.SqType.String(), []transport.PacketAttribute{
		{Key: "Handler", Value: g.HandlerID},
	}
}

type PrintValue struct {
	SqType      uint16
	OwnerName   string
	ExtTypeName string
	Indicator   uint16
	Precision   uint16
	RowID       uint32
	Value       interface{}
}

type FproutineResponse struct {
	SqType  constants.SQLCommandType
	Valuser []PrintValue
}

func (f *FproutineResponse) PacketAttributes() (string, []transport.PacketAttribute) {
	var fieldAttrs []transport.PacketAttribute
	for i, field := range f.Valuser {
		fpData := []transport.PacketAttribute{
			{Key: "SqType", Value: typeconv.FormatTypeNullable(uint16(field.SqType))},
			{Key: "Indicator", Value: field.Indicator},
			{Key: "Precision", Value: field.Precision},
			{Key: "Data", Value: util.LogTruncateValue(field.Value, 8)},
		}
		fieldAttrs = append(fieldAttrs, transport.PacketAttribute{
			Key:   fmt.Sprintf("%d) Field", i),
			Value: fpData,
		})
	}
	return f.SqType.String(), []transport.PacketAttribute{
		{Key: "Fields", Value: fieldAttrs},
	}
}

type LodataResponse struct {
	SqType    constants.SQLCommandType
	OpType    uint16
	TotalSize int32
	PartSize  int32
	Data      []byte
}

func (l *LodataResponse) PacketAttributes() (string, []transport.PacketAttribute) {
	return l.SqType.String(), []transport.PacketAttribute{
		{Key: "OpType", Value: l.OpType},
		{Key: "TotalSize", Value: l.TotalSize},
	}
}

type CostResponse struct {
	SqType constants.SQLCommandType
	Rows   uint32
	RowIO  uint32
}

func (c *CostResponse) PacketAttributes() (string, []transport.PacketAttribute) {
	return c.SqType.String(), []transport.PacketAttribute{
		{Key: "Estimated Rows", Value: c.Rows},
		{Key: "Estimated IO", Value: c.RowIO},
	}
}

type BlobResponse struct {
	SqType constants.SQLCommandType
	Data   []byte
}

func (b *BlobResponse) PacketAttributes() (string, []transport.PacketAttribute) {
	return b.SqType.String(), []transport.PacketAttribute{
		{Key: "DataStat", Value: fmt.Sprintf("<%d bytes of BLOB DATA> about %d batch", len(b.Data), len(b.Data)/1024+1)},
	}
}

type XactstatResponse struct {
	SqType   constants.SQLCommandType
	Event    uint16
	NewLevel uint16
	OldLevel uint16
}

func (x *XactstatResponse) PacketAttributes() (string, []transport.PacketAttribute) {
	return x.SqType.String(), []transport.PacketAttribute{
		{Key: "Event", Value: x.Event},
		{Key: "NewLevel", Value: x.NewLevel},
		{Key: "OldLevel", Value: x.OldLevel},
	}
}

type DoneResponse struct {
	SqType      constants.SQLCommandType
	WarningCode uint16
	Rows        uint32
	RowID       uint32
	SerialID    int32
}

func (d *DoneResponse) PacketAttributes() (string, []transport.PacketAttribute) {
	return d.SqType.String(), []transport.PacketAttribute{
		{Key: "WarningCode", Value: d.WarningCode},
		{Key: "Rows", Value: d.Rows},
		{Key: "RowID", Value: d.RowID},
		{Key: "SerialID", Value: d.SerialID},
	}
}

type InsertDoneResponse struct {
	SqType      constants.SQLCommandType
	SerialID    int64 //int8
	RefSerialID uint64
}

func (i *InsertDoneResponse) PacketAttributes() (string, []transport.PacketAttribute) {
	return i.SqType.String(), []transport.PacketAttribute{
		{Key: "SerialID", Value: i.SerialID},
		{Key: "RefSerialID", Value: i.RefSerialID},
	}
}

type ErrorResponse struct {
	SqType   constants.SQLCommandType
	ErrCode  int16
	ISAMCode int16
	Offset   uint32
	ErrLen   uint16
	ErrMsg   string
}

func (e *ErrorResponse) Error() string {
	return fmt.Sprintf("database error code=%d, isam=%d, message=%q", e.ErrCode, e.ISAMCode, e.ErrMsg)
}
func (e *ErrorResponse) PacketAttributes() (string, []transport.PacketAttribute) {
	return e.SqType.String(), []transport.PacketAttribute{
		{Key: "ErrCode", Value: e.ErrCode},
		{Key: "ISAMCode", Value: e.ISAMCode},
		{Key: "Offset", Value: e.Offset},
		{Key: "ErrLen", Value: e.ErrLen},
		{Key: "ErrMsg", Value: e.ErrMsg},
	}
}

type DescExtInfo struct {
	ExtID         uint32
	OwnerName     string
	ExtTypeName   string
	PassByRefFlag uint16
	Alignment     uint16
	SourceType    uint32
}

type DescFieldInfo struct {
	Idx     uint32
	Offset  uint32
	Type    uint16
	Len     uint32
	ExtInfo DescExtInfo
	Name    string
}

type DescResponse struct {
	SqType    constants.SQLCommandType
	StmtType  uint16
	StmtID    uint16
	ECost     uint32
	TupleSize uint32
	Output    uint16
	TableSize uint32
	BindNum   uint16
	Fields    []DescFieldInfo
}

func (d *DescResponse) PacketAttributes() (string, []transport.PacketAttribute) {
	var fieldAttrs []transport.PacketAttribute
	for i, field := range d.Fields {
		drData := []transport.PacketAttribute{
			{Key: "Idx", Value: field.Idx},
			{Key: "Offset", Value: field.Offset},
			{Key: "Type", Value: typeconv.FormatTypeNullable(field.Type)},
			{Key: "Len", Value: field.Len},
		}
		if field.ExtInfo.ExtID != 0 {
			drData = append(drData, []transport.PacketAttribute{
				{Key: "# ExtType ...", Value: "----------------"},
				{Key: "ExtID", Value: field.ExtInfo.ExtID},
				{Key: "OwnerName", Value: field.ExtInfo.OwnerName},
				{Key: "ExtTypeName", Value: field.ExtInfo.ExtTypeName},
				{Key: "PassByRefFlag", Value: field.ExtInfo.PassByRefFlag},
				{Key: "Alignment", Value: field.ExtInfo.Alignment},
				{Key: "SourceType", Value: field.ExtInfo.SourceType},
			}...)
		}
		fieldAttrs = append(fieldAttrs, transport.PacketAttribute{
			Key:   fmt.Sprintf("%d) Field '%s'", i, field.Name),
			Value: drData,
		})
	}

	return d.SqType.String(), []transport.PacketAttribute{
		{Key: "StmtType", Value: d.StmtType},
		{Key: "StmtID", Value: d.StmtID},
		{Key: "ECost", Value: d.ECost},
		{Key: "TupleSize", Value: d.TupleSize},
		{Key: "TableSize", Value: d.TableSize},
		// {Key: "BindNum", Value: d.BindNum},
		{Key: "Output", Value: d.Output},
		{Key: "Fields", Value: fieldAttrs},
	}
}

type TupleResponse struct {
	SqType     constants.SQLCommandType
	WarnCode   uint16
	TupleLen   uint32
	FieldsData []byte
}

func (t *TupleResponse) PacketAttributes() (string, []transport.PacketAttribute) {
	return t.SqType.String(), []transport.PacketAttribute{
		{Key: "WarnCode", Value: t.WarnCode},
		{Key: "TupleLen", Value: t.TupleLen},
	}
}

// 定义 Tuple 列表包装类型
type TupleList struct {
	Tuples []*TupleResponse
}

func (t *TupleList) PacketAttributes() (string, []transport.PacketAttribute) {
	var allAttrs []transport.PacketAttribute
	for i, tuple := range t.Tuples {
		_, attrs := tuple.PacketAttributes()
		allAttrs = append(allAttrs, transport.PacketAttribute{
			Key:   fmt.Sprintf("--- TUPLE[%d] ---", i),
			Value: "",
		})
		allAttrs = append(allAttrs, attrs...)
	}
	return constants.SQ_TUPLE.String(), allAttrs
}

type IdescField struct {
	SqlType uint16
	Length  uint32
	ExtInfo DescExtInfo
}

type IdescResponse struct {
	SqType   constants.SQLCommandType
	FieldCnt uint16
	Fields   []IdescField
}

func (i *IdescResponse) PacketAttributes() (string, []transport.PacketAttribute) {
	var fieldAttrs []transport.PacketAttribute
	for ii, field := range i.Fields {
		idrData := []transport.PacketAttribute{
			{Key: "Type", Value: typeconv.FormatTypeNullable(field.SqlType)},
			{Key: "Len", Value: field.Length},
		}
		if field.ExtInfo.ExtID != 0 {
			idrData = append(idrData, []transport.PacketAttribute{
				{Key: "# ExtType ...", Value: "----------------"},
				{Key: "ExtID", Value: field.ExtInfo.ExtID},
				{Key: "OwnerName", Value: field.ExtInfo.OwnerName},
				{Key: "ExtTypeName", Value: field.ExtInfo.ExtTypeName},
				{Key: "PassByRefFlag", Value: field.ExtInfo.PassByRefFlag},
				{Key: "Alignment", Value: field.ExtInfo.Alignment},
				{Key: "SourceType", Value: field.ExtInfo.SourceType},
			}...)
		}

		fieldAttrs = append(fieldAttrs, transport.PacketAttribute{
			Key:   fmt.Sprintf("%d) Field", ii),
			Value: idrData,
		})
	}

	return i.SqType.String(), []transport.PacketAttribute{
		{Key: "FieldCnt", Value: i.FieldCnt},
		{Key: "Fields", Value: fieldAttrs},
	}
}

type NilLogField struct {
	Name string
}

func (n *NilLogField) PacketAttributes() (string, []transport.PacketAttribute) {
	return n.Name, []transport.PacketAttribute{}
}
