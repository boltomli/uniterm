// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package constants

// 定义所有可能的数据库类型
const (
	SQLCHAR       uint16 = 0
	SQLSMINT             = 1
	SQLINT               = 2
	SQLFLOAT             = 3
	SQLSMFLOAT           = 4
	SQLDECIMAL           = 5
	SQLSERIAL            = 6
	SQLDATE              = 7
	SQLMONEY             = 8
	SQLNULL              = 9
	SQLDTIME             = 10
	SQLBYTES             = 11
	SQLTEXT              = 12
	SQLVCHAR             = 13
	SQLINTERVAL          = 14
	SQLNCHAR             = 15
	SQLNVCHAR            = 16
	SQLINT8              = 17
	SQLSERIAL8           = 18
	SQLSET               = 19
	SQLMULTISET          = 20
	SQLLIST              = 21
	SQLROW               = 22
	SQLCOLLECTION        = 23
	SQLROWREF            = 24
	SQLUDTVAR            = 40 // 注意：SQLXXX 值从 25 到 39 是保留的，以避免与该范围内保留的PTXXX值发生冲突
	SQLUDTFIXED          = 41
	SQLSTREAM            = SQLUDTFIXED //SQLUDTFIXED 的同义词
	SQLREFSER8           = 42
	SQLLVARCHAR          = 43 // 这些类型由前端使用，它们不是后端中的真实主要类型
	SQLSENDRECV          = 44
	SQLBOOL              = 45
	SQLIMPEXP            = 46
	SQLIMPEXPBIN         = 47
	SQLUDRDEFAULT        = 48
	SQLUNKNOWN           = 51
	SQLBIGINT            = 52
	SQLBIGSERIAL         = 53
	SQL_ORA_IT           = 60 // 为 oracle 集合添加开始
	SQL_ORA_AA           = 61
	SQL_ORA_VA           = 62
	SQLVCHAR2            = 63
	SQLNVCHAR2           = 64
	SQLDTIMETZ           = 65
	SQLBIGINTUNS         = 66
	SQLTINYINT           = 67
	SQLMDINT             = 68
	SQLBIT               = 69
	SQLBINARY            = 70
	SQLVARBINARY         = 71
	SQLJSON              = 72
	SQLROWID             = 73
	SQLMAXTYPES          = 80 //  不知道多少  反正需要 大于  > SQLNVCHAR2
)

const (
	SQLLABEL      uint16 = SQLINT
	SQLTYPEMASK          = 0xFF   // 类型掩码
	SQLNONULL            = 0x0100 // 禁止空值
	SQLHOST              = 0x0200 // 值来自主机变量
	SQLNETFLTLIT         = 0x0400 // 网络后端的浮点转十进制
	SQLDISTINCT          = 0x0800 // 区分位
	SQLNAME              = 0x1000 //
	SQLDLVARCHAR         = 0x2000 // lvarchar 的区分
	SQLBOOLEAN           = 0x4000 // boolean 的区分
	SQLCLIENTCOLL        = 0x8000 // 集合在客户端处理
	SQLROWTYPE           = 0x4000 // 可变长行类型
	SQLCSTTYPE           = 0x1000 // 构造类型标志
)

const (
	XID_LVARCHAR         = 1
	XID_SENDRECV         = 2
	XID_IMPEXP           = 3
	XID_IMPEXPBIN        = 4
	XID_BOOLEAN          = 5
	XID_POINTER          = 6
	XID_INDEXKEYARRAY    = 7
	XID_RTNPARAMTYPES    = 8
	XID_SELFUNCARGS      = 9
	XID_BLOB             = 10
	XID_CLOB             = 11
	XID_LOLIST           = 12
	XID_LO_SPEC          = 13
	XID_LO_STAT          = 14
	XID_STAT             = 15
	XID_CLIENTBINVAL     = 16
	XID_STREAM           = 17
	XID_IDSSECURITYLABEL = 18
	XID_IDSELEMENTENC    = 19
	XID_IDSCOVERINGINFO  = 20
	XID_LLVC             = 24
	XID_JSON             = 25
	XID_BSON             = 26
	LASTBUILTINXIDTYPE   = XID_BSON
	XID_CLOB2            = 29
	XID_RAW              = 35 // varbinary  BINARY
	XID_VARBINARY        = 37 // ？变
)
