// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package transport

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const traceFileNameFmt = "gbase8s_trace_%s.log"

var (
	traceEnabled bool
	traceFile    *os.File
	traceMu      sync.Mutex

	traceInitOnce sync.Once
)

type PacketLoggable interface {
	PacketAttributes() (string, []PacketAttribute)
}
type PacketAttribute struct {
	Key   string
	Value interface{}
}

type protocolTrace struct {
	indent string
}

func initProtocolTrace() {
	env := strings.TrimSpace(os.Getenv("SQLIDEBUG"))
	if env == "" {
		return
	}

	// 只支持格式：2:/path/to/dir（level 必须为 2）
	idx := strings.Index(env, ":")
	if idx == -1 || env[:idx] != "2" {
		fmt.Fprintf(os.Stderr, "gbase8s: SQLIDEBUG format invalid, expected '2:/path/to/dir', got %q\n", env)
		return
	}

	logDir := env[idx+1:]
	if logDir == "" {
		fmt.Fprintf(os.Stderr, "gbase8s: SQLIDEBUG missing directory path, expected '2:/path/to/dir'\n")
		return
	}

	if err := os.MkdirAll(logDir, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create trace directory %s: %v\n", logDir, err)
		return
	}

	fullPath := filepath.Join(logDir, fmt.Sprintf(traceFileNameFmt, time.Now().Format("20060102150405")))
	f, err := os.Create(fullPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create trace file %s: %v\n", fullPath, err)
		return
	}

	traceMu.Lock()
	traceEnabled = true
	traceFile = f
	traceMu.Unlock()
}

func NewProtocolTrace() *protocolTrace {
	traceInitOnce.Do(initProtocolTrace)
	return &protocolTrace{
		indent: "    ",
	}
}

func (l *protocolTrace) TraceReceive(attributes PacketLoggable, isHeader bool) {
	l.tracePacket(attributes, "S -> C", isHeader)
}

func (l *protocolTrace) TraceSend(attributes PacketLoggable, isHeader bool) {
	l.tracePacket(attributes, "C -> S", isHeader)
}

func (l *protocolTrace) tracePacket(attributes PacketLoggable, direction string, isHeader bool) {
	traceMu.Lock()
	enabled := traceEnabled
	traceMu.Unlock()
	if !enabled {
		return
	}

	if isHeader {
		l.logHeader(direction, time.Now())
	}

	cmdName, attrs := attributes.PacketAttributes()
	if cmdName != "" {
		l.logCommandName(cmdName)
		l.logAttributes(attrs)
	}
}

func (l *protocolTrace) logHeader(direction string, timestamp time.Time) {
	trace("\n%-16s  %s\n", direction, timestamp.Format("15:04:05.000000"))
}

func (l *protocolTrace) logCommandName(cmdName string) {
	trace("%s> %s\n", l.indent, cmdName)
}

func (l *protocolTrace) logAttributes(attrs []PacketAttribute) {
	l.logAttributesWithIndent(attrs, l.indent+l.indent)
}

func (l *protocolTrace) logAttributesWithIndent(attrs []PacketAttribute, currentIndent string) {
	if len(attrs) == 0 {
		return
	}
	const maxKeyWidth = 20

	maxKeyLen := 0
	for _, a := range attrs {
		if _, isNested := a.Value.([]PacketAttribute); !isNested {
			if len(a.Key) > maxKeyLen {
				maxKeyLen = len(a.Key)
			}
		}
	}
	if maxKeyLen > maxKeyWidth {
		maxKeyLen = maxKeyWidth
	}

	for _, a := range attrs {
		if nestedAttrs, ok := a.Value.([]PacketAttribute); ok {
			trace("%s%s\n", currentIndent, a.Key)
			// 递归时增加一个 tab
			l.logAttributesWithIndent(nestedAttrs, currentIndent+"\t")
		} else {
			trace("%s%-*s: %v\n", currentIndent, maxKeyLen, a.Key, a.Value)
		}
	}
}

func trace(format string, args ...interface{}) {
	traceMu.Lock()
	defer traceMu.Unlock()
	if traceFile == nil {
		return
	}

	fmt.Fprintf(traceFile, format, args...)
}
