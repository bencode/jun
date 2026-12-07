package agent

import (
	"encoding/binary"
	"testing"
)

func TestProcArgsGiveTheEnvironment(t *testing.T) {
	b := binary.LittleEndian.AppendUint32(nil, 2)
	b = append(b, "/usr/local/bin/claude\x00\x00\x00\x00claude\x00--resume\x00CLAUDE_CONFIG_DIR=/h/rec\x00A=b=c\x00\x00\x00"...)
	env, err := parseProcArgs(b)
	if err != nil || env["CLAUDE_CONFIG_DIR"] != "/h/rec" || env["A"] != "b=c" || len(env) != 2 {
		t.Fatalf("%v %v", env, err)
	}
	if _, err := parseProcArgs(b[:3]); err == nil {
		t.Fatal("a short one taken")
	}
}
