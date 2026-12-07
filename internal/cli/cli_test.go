package cli

import "testing"

func TestParseBytes(t *testing.T){cases:=map[string]int64{"0":0,"256m":256<<20,"2MB":2<<20,"1g":1<<30,"4kb":4<<10};for in,want:=range cases{got,e:=parseBytes(in);if e!=nil||got!=want{t.Errorf("parseBytes(%q)=%d,%v want %d",in,got,e,want)}}}
func TestParseBytesRejectsInvalid(t *testing.T){for _,in:=range []string{"-1","wat","999999999999999999999g"}{if _,e:=parseBytes(in);e==nil{t.Errorf("parseBytes(%q) unexpectedly succeeded",in)}}}
