// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package asf

import (
	"encoding/binary"

	"gitee.com/GBase8s/go-gbase8s/internal/transport"
	"gitee.com/GBase8s/go-gbase8s/internal/util"
)

func (p *PF) getStrVal(conn transport.Transport) (str string, err error) {
	op := util.Op("pf_get_str_val")
	lenBytes, err := conn.ReadN(2)
	if err != nil {
		return "", op.Wrap(util.KindIO, "failed to read string length", err)
	}

	strLen := binary.BigEndian.Uint16(lenBytes)
	data, err := conn.ReadN(int(strLen))
	if err != nil {
		return "", op.Wrap(util.KindIO, "failed to read string data", err)
	}
	return string(data), nil
}

func (p *PF) DecodeResp(conn transport.Transport) (*PfResponse, error) {
	respMsg := new(PfResponse)
	op := util.Op("pf_decode_resp")
	// 批量读取前3个字段: assoc(2) + ascBinary(2) + protLevel(4) = 8字节
	headerBuf1, err := conn.ReadN(8)
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read assoc/ascBinary/protLevel", err)
	}
	respMsg.Assoc = binary.BigEndian.Uint16(headerBuf1[0:2])
	respMsg.AscBinary = binary.BigEndian.Uint16(headerBuf1[2:4])
	respMsg.ProtLevel = binary.BigEndian.Uint32(headerBuf1[4:8])
	fltType, err := p.getStrVal(conn)
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read fltType", err)
	}
	respMsg.FltType = fltType

	// 读取ascBparms字段---
	ascBparmsBytes, err := conn.ReadN(2)
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read ascBparms", err)
	}
	respMsg.AscBparms = binary.BigEndian.Uint16(ascBparmsBytes)
	applType, err := conn.ReadN(FixedBlk12)
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read applType", err)
	}
	applVersion, err := p.getStrVal(conn)
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read applVersion", err)
	}
	applSerial, err := p.getStrVal(conn)
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read applSerial", err)
	}
	applName, err := p.getStrVal(conn)
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read applName", err)
	}
	respMsg.ApplID = applID{
		Type:    string(applType),
		Version: applVersion,
		Serial:  applSerial,
		Name:    applName,
	}
	// 批量读取能力字段: cap1(4) + cap2(4) + cap3(4) = 12字节
	capBuf, err := conn.ReadN(12)
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read capability fields", err)
	}
	respMsg.Cap1 = binary.BigEndian.Uint32(capBuf[0:4])
	respMsg.Cap2 = binary.BigEndian.Uint32(capBuf[4:8])
	respMsg.Cap3 = binary.BigEndian.Uint32(capBuf[8:12])

	// 读取用户相关字段: uType(2) + uName(2) + uPwd(2) = 6字节 ---
	userTypeBuf, err := conn.ReadN(6)
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read user type fields", err)
	}
	respMsg.UserType = binary.BigEndian.Uint16(userTypeBuf[0:2])
	respMsg.UserID = binary.BigEndian.Uint16(userTypeBuf[2:4])
	respMsg.UserPwd = binary.BigEndian.Uint16(userTypeBuf[4:6])

	// 读取sqlProt固定长度字段 --
	sqlProt, err := conn.ReadN(FixedBlk8)
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read sqlProt", err)
	}
	respMsg.Sqlprot = string(sqlProt)
	levsqlProtBytes, err := conn.ReadN(4)
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read levsqlProt", err)
	}
	respMsg.LevsqlProt = binary.BigEndian.Uint32(levsqlProtBytes)
	netProt, err := conn.ReadN(FixedBlk8)
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read netProt", err)
	}
	respMsg.NetProt = string(netProt)
	levnetProtBytes, err := conn.ReadN(4)
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read levnetProt", err)
	}
	respMsg.LevnetProt = binary.BigEndian.Uint32(levnetProtBytes)

	// ASCINITRESP 初始化返回信息 批量读取初始化响应字段前部分: ascInitResp(2) + exception(FixedBlk6) + isqlcode(2) + dmfErr(2) + warnings(2) + numErrors(2) = 16字节
	initRespBuf, err := conn.ReadN(16)
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read init response fields", err)
	}
	respMsg.AscInitResp = binary.BigEndian.Uint16(initRespBuf[0:2])
	numErr := binary.BigEndian.Uint16(initRespBuf[14:16])
	if numErr != 0 {
		return nil, op.Newf(util.KindProtocol, "server returned errors: %d", numErr)
	}
	respMsg.AscRespData = initResp{
		Exception: string(initRespBuf[2:8]), // FixedBlk6
		Isqlcode:  binary.BigEndian.Uint16(initRespBuf[8:10]),
		DmfErr:    binary.BigEndian.Uint16(initRespBuf[10:12]),
		Warnings:  binary.BigEndian.Uint16(initRespBuf[12:14]),
		NumErrors: numErr,
	}

	// ASCPINFO 进程信息 批量读取pinfo相关字段: ascPinfo(2) + xassocID(4) + pid(4) + tid(4) = 14字节
	pinfoHeaderBuf, err := conn.ReadN(14)
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read pinfo header fields", err)
	}
	respMsg.AscPinfo = binary.BigEndian.Uint16(pinfoHeaderBuf[0:2])
	respMsg.AscPinfoData = pinfoResp{
		XassocID: binary.BigEndian.Uint32(pinfoHeaderBuf[2:6]),
		Pid:      binary.BigEndian.Uint32(pinfoHeaderBuf[6:10]),
		Tid:      binary.BigEndian.Uint32(pinfoHeaderBuf[10:14]),
	}

	// 读取pinfo字符串字段（变长字段）
	nodename, err := p.getStrVal(conn)
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read nodename", err)
	}
	respMsg.AscPinfoData.Nodename = nodename

	ctty, err := p.getStrVal(conn)
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read ctty", err)
	}
	respMsg.AscPinfoData.Ctty = ctty

	cwd, err := p.getStrVal(conn)
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read cwd", err)
	}
	respMsg.AscPinfoData.Cwd = cwd

	//ASCUMASK掩码信息 批量读取umask相关字段: ascUmask(2) + umaskLen(2) + umask(4) = 8字节
	umaskBuf, err := conn.ReadN(8)
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read umask fields", err)
	}

	respMsg.AscUmask = binary.BigEndian.Uint16(umaskBuf[0:2])
	respMsg.UmaskLen = binary.BigEndian.Uint16(umaskBuf[2:4])
	respMsg.Umask = binary.BigEndian.Uint32(umaskBuf[4:8])

	// ASCMISC_60 其他信息 批量读取misc60相关字段: ascMisc60(2) + proLen(2) + uid(4) + gid(4) = 12字节
	miscBuf, err := conn.ReadN(12)
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read misc fields", err)
	}

	respMsg.AscMisc60 = binary.BigEndian.Uint16(miscBuf[0:2])
	respMsg.ProLen = binary.BigEndian.Uint16(miscBuf[2:4])
	respMsg.Uid = binary.BigEndian.Uint32(miscBuf[4:8])
	respMsg.Gid = binary.BigEndian.Uint32(miscBuf[8:12])
	program, err := p.getStrVal(conn)
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read program", err)
	}
	respMsg.Program = program

	// ASCEOT结束 读取最后的ascEof字段: 2字节
	eofBytes, err := conn.ReadN(2)
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read ascEof", err)
	}
	respMsg.AscEof = binary.BigEndian.Uint16(eofBytes)

	return respMsg, nil
}
