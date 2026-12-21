// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package asf

type SLResponse struct {
	Len    uint16
	Type   byte
	Attr   byte
	Option uint16
}

type PfResponse struct {
	Assoc uint16

	AscBinary uint16
	ProtLevel uint32
	FltType   string

	AscBparms  uint16
	ApplID     applID
	Cap1       uint32
	Cap2       uint32
	Cap3       uint32
	UserType   uint16
	UserID     uint16
	UserPwd    uint16
	Sqlprot    string
	LevsqlProt uint32
	NetProt    string
	LevnetProt uint32

	AscInitResp uint16
	AscRespData initResp

	AscPinfo     uint16
	AscPinfoData pinfoResp

	AscUmask uint16
	UmaskLen uint16
	Umask    uint32

	AscMisc60 uint16
	ProLen    uint16
	Uid       uint32
	Gid       uint32
	Program   string

	AscEof uint16
}

type applID struct {
	Type    string
	Version string
	Serial  string
	Name    string
}
type initResp struct {
	Exception string
	Isqlcode  uint16
	DmfErr    uint16
	Warnings  uint16
	NumErrors uint16
}

type pinfoResp struct {
	XassocID uint32
	Pid      uint32
	Tid      uint32
	Nodename string
	Ctty     string
	Cwd      string
}
