// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package asf

import (
	"bytes"
	"os"

	"gitee.com/GBase8s/go-gbase8s/internal/transport"
	"gitee.com/GBase8s/go-gbase8s/internal/util"
)

type PF struct {
	Name    string
	Pwd     string
	SrvName string
	DBName  string
	Params  map[string]string
}

func (p *PF) EncodeReq() ([]byte, error) {
	var buf bytes.Buffer
	op := util.Op("pf_encode_req")
	if err := setAssoc(&buf); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to set assoc", err)
	}
	if err := setAscBinary(&buf); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to set asc binary", err)
	}
	if err := setAscBparms(&buf, p.Name, p.Pwd); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to set asc bparms", err)
	}
	if err := setAscInitReq(&buf, p.SrvName, p.DBName); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to set asc init req", err)
	}
	if err := setAscEnv(&buf, p.Params); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to set asc env", err)
	}
	if err := setAscProc(&buf); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to set process info", err)
	}
	if err := transport.WriteUShort(&buf, SQ_ASCEOT); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write end marker", err)
	}
	return buf.Bytes(), nil
}

func setAssoc(buf *bytes.Buffer) error {
	op := util.Op("set_assoc")
	if err := transport.WriteUShort(buf, SQ_ASSOC); err != nil {
		return op.Wrap(util.KindIO, "failed to write assoc", err)
	}
	return nil
}

func setAscBinary(buf *bytes.Buffer) error {
	op := util.Op("set_asc_binary")
	if err := transport.WriteUShort(buf, SQ_ASCBINARY); err != nil {
		return op.Wrap(util.KindIO, "failed to write asc binary", err)
	}
	if err := transport.WriteUInt(buf, pfRestore); err != nil {
		return op.Wrap(util.KindIO, "failed to write restore value", err)
	}
	if err := transport.WriteCLenStyleStr(buf, fltTypt); err != nil {
		return op.Wrap(util.KindIO, "failed to write flt type", err)
	}
	return nil
}

func setAscBparms(buf *bytes.Buffer, name, pwd string) error {
	op := util.Op("set_asc_bparms")
	if err := transport.WriteUShort(buf, SQ_ASCBPARMS); err != nil {
		return op.Wrap(util.KindIO, "failed to write asc bparms", err)
	}
	if err := transport.WriteFixedStr(buf, applType, FixedBlk12); err != nil {
		return op.Wrap(util.KindIO, "failed to write appl type", err)
	}
	if err := transport.WriteCLenStyleStr(buf, applVersion); err != nil {
		return op.Wrap(util.KindIO, "failed to write appl version", err)
	}
	if err := transport.WriteCLenStyleStr(buf, applSerial); err != nil {
		return op.Wrap(util.KindIO, "failed to write appl serial", err)
	}
	if err := transport.WriteCLenStyleStr(buf, applName); err != nil {
		return op.Wrap(util.KindIO, "failed to write appl name", err)
	}

	if err := transport.WriteUInt(buf, cap1); err != nil {
		return op.Wrap(util.KindIO, "failed to write value 316", err)
	}
	if err := transport.WriteUInt(buf, cap2); err != nil {
		return op.Wrap(util.KindIO, "failed to write zero value", err)
	}
	if err := transport.WriteUInt(buf, cap3); err != nil {
		return op.Wrap(util.KindIO, "failed to write second zero value", err)
	}

	if err := transport.WriteUShort(buf, utypeInternet); err != nil {
		return op.Wrap(util.KindIO, "failed to write user type", err)
	}
	if err := transport.WriteCLenStyleStr(buf, name); err != nil {
		return op.Wrap(util.KindIO, "failed to write username", err)
	}
	if err := transport.WriteCLenStyleStr(buf, pwd); err != nil {
		return op.Wrap(util.KindIO, "failed to write password", err)
	}

	if err := transport.WriteFixedStr(buf, sqlprot, FixedBlk8); err != nil {
		return op.Wrap(util.KindIO, "failed to write sql prot", err)
	}
	if err := transport.WriteUInt(buf, sqlprotLev); err != nil {
		return op.Wrap(util.KindIO, "failed to write sql prot level", err)
	}
	if err := transport.WriteFixedStr(buf, netprot, FixedBlk8); err != nil {
		return op.Wrap(util.KindIO, "failed to write net prot", err)
	}
	if err := transport.WriteUInt(buf, netprotLev); err != nil {
		return op.Wrap(util.KindIO, "failed to write net prot level", err)
	}
	return nil
}

func setAscInitReq(buf *bytes.Buffer, srvname, dbname string) error {
	op := util.Op("set_asc_init_req")
	if err := transport.WriteUShort(buf, SQ_ASCINITREQ); err != nil {
		return op.Wrap(util.KindIO, "failed to write asc init req", err)
	}
	if err := transport.WriteUShort(buf, asfConnect); err != nil {
		return op.Wrap(util.KindIO, "failed to write stmt type", err)
	}
	if err := transport.WriteUInt(buf, stmtOptions); err != nil {
		return op.Wrap(util.KindIO, "failed to write stmt options", err)
	}
	if err := transport.WriteCLenStyleStr(buf, srvname); err != nil {
		return op.Wrap(util.KindIO, "failed to write server name", err)
	}
	if err := transport.WriteCLenStyleStr(buf, dbname); err != nil {
		return op.Wrap(util.KindIO, "failed to write database name", err)
	}
	if err := transport.WriteCLenStyleStr(buf, emptyStr); err != nil {
		return op.Wrap(util.KindIO, "failed to write zero string value 1", err)
	}
	if err := transport.WriteCLenStyleStr(buf, emptyStr); err != nil {
		return op.Wrap(util.KindIO, "failed to write zero string value 2", err)
	}
	if err := transport.WriteCLenStyleStr(buf, emptyStr); err != nil {
		return op.Wrap(util.KindIO, "failed to write zero string value 3", err)
	}
	if err := transport.WriteCLenStyleStr(buf, emptyStr); err != nil {
		return op.Wrap(util.KindIO, "failed to write zero string value 4", err)
	}
	return nil
}

func setAscEnv(buf *bytes.Buffer, data map[string]string) error {
	op := util.Op("set_asc_env")
	if err := transport.WriteUShort(buf, SQ_ASCENV); err != nil {
		return op.Wrap(util.KindIO, "failed to write asc env", err)
	}
	if err := transport.WriteUShort(buf, uint16(len(data))); err != nil {
		return op.Wrap(util.KindIO, "failed to write env count", err)
	}
	for k, v := range data {
		if err := transport.WriteCLenStyleStr(buf, k); err != nil {
			return op.Wrap(util.KindIO, "failed to write env key", err)
		}
		if err := transport.WriteCLenStyleStr(buf, v); err != nil {
			return op.Wrap(util.KindIO, "failed to write env value", err)
		}
	}
	return nil
}

// 默认指向 os 标准库，测试里可替换成返回错误的桩。
var (
	ascHostname   = os.Hostname
	ascGetwd      = os.Getwd
	ascExecutable = os.Executable
)

func setAscProc(buf *bytes.Buffer) error {
	op := util.Op("set_asc_proc")
	if err := transport.WriteUShort(buf, SQ_ASCPINFO); err != nil {
		return op.Wrap(util.KindIO, "failed to write asc pinfo", err)
	}
	if err := transport.WriteUInt(buf, zeroVal); err != nil {
		return op.Wrap(util.KindIO, "failed to write zero value 1", err)
	}
	if err := transport.WriteUInt(buf, uint32(os.Getpid())); err != nil {
		return op.Wrap(util.KindIO, "failed to write process id", err)
	}
	if err := transport.WriteUInt(buf, zeroVal); err != nil {
		return op.Wrap(util.KindIO, "failed to write zero value 2", err)
	}
	// 主机名、工作目录、可执行文件路径只是上报给服务端的会话附属信息，
	// 都不是理论场景。同一封包里的 TTY 一直就是取不到则发空串。
	hostname, _ := ascHostname()
	if err := transport.WriteCLenStyleStr(buf, hostname); err != nil {
		return op.Wrap(util.KindIO, "failed to write hostname", err)
	}
	tty := os.Getenv("TTY")
	if err := transport.WriteCLenStyleStr(buf, tty); err != nil {
		return op.Wrap(util.KindIO, "failed to write tty", err)
	}
	cwd, _ := ascGetwd()
	if err := transport.WriteCLenStyleStr(buf, cwd); err != nil {
		return op.Wrap(util.KindIO, "failed to write current working directory", err)
	}

	if err := transport.WriteUShort(buf, SQ_ASCUMASK); err != nil {
		return op.Wrap(util.KindIO, "failed to write asc umask", err)
	}
	if err := transport.WriteUShort(buf, 4); err != nil {
		return op.Wrap(util.KindIO, "failed to write umask length", err)
	}
	if err := transport.WriteUInt(buf, 0); err != nil {
		return op.Wrap(util.KindIO, "failed to write umask value", err)
	}

	program, _ := ascExecutable()
	if err := transport.WriteUShort(buf, SQ_ASCMISC_60); err != nil {
		return op.Wrap(util.KindIO, "failed to write asc misc60", err)
	}
	// 10 = 4 + 4 + 2  (+1 程序 0 结束长度+1)
	if err := transport.WriteUShort(buf, uint16(10+len(program)+1)); err != nil {
		return op.Wrap(util.KindIO, "failed to write program length", err)
	}
	if err := transport.WriteUInt(buf, uint32(os.Getuid())); err != nil {
		return op.Wrap(util.KindIO, "failed to write user id", err)
	}
	if err := transport.WriteUInt(buf, uint32(os.Getgid())); err != nil {
		return op.Wrap(util.KindIO, "failed to write second user id", err)
	}
	if err := transport.WriteCLenStyleStr(buf, program); err != nil {
		return op.Wrap(util.KindIO, "failed to write program", err)
	}

	// fmt.Printf("->>program:%+v, cwd:%+v, tty:%+v; hostname:%+v; uid:%+v; gid:%+v; pid:%+v; \n",
	// program, cwd, tty, hostname, os.Getegid(), os.Getuid(), os.Getpid())
	return nil
}
