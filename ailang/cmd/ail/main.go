package main

import (
	"ailang/engine"
	"bufio"
	"fmt"
	"io"
	"os"
)

func die(s string) {
	fmt.Fprintln(os.Stderr, s)
	os.Exit(2)
}
func read(path string) []byte {
	var f *os.File
	if path == "-" {
		f = os.Stdin
	} else {
		var e error
		f, e = os.Open(path)
		if e != nil {
			die(e.Error())
		}
		defer f.Close()
	}
	b, e := io.ReadAll(io.LimitReader(f, engine.MaxRequest+1))
	if e != nil || len(b) > engine.MaxRequest {
		die("input too large or unavailable")
	}
	return b
}
func data(path string) any {
	v, e := engine.Decode(read(path))
	if e != nil {
		die(e.Error())
	}
	return v
}
func main() {
	args := os.Args[1:]
	if len(args) == 1 && args[0] == "batch" {
		s := bufio.NewScanner(os.Stdin)
		s.Buffer(nil, engine.MaxRequest+2)
		for s.Scan() {
			fmt.Println(string(engine.Request(s.Bytes())))
		}
		if s.Err() != nil {
			die(s.Err().Error())
		}
		return
	}
	if len(args) < 2 {
		die("ail batch | run file [input.json] | check file [tests.json] | focus file name | edit file 'f(x)=...' tests.json newfile")
	}
	req := engine.Object{"op": args[0], "source": string(read(args[1]))}
	switch args[0] {
	case "run":
		if len(args) == 2 {
			req["input"] = data("-")
		} else if len(args) == 3 {
			req["input"] = data(args[2])
		} else {
			die("run file [input]")
		}
	case "check":
		if len(args) == 3 {
			req["tests"] = data(args[2])
		} else if len(args) != 2 {
			die("check file [tests]")
		}
	case "focus":
		if len(args) != 3 {
			die("focus file name")
		}
		req["target"] = args[2]
	case "edit":
		if len(args) != 5 {
			die("edit file 'f(x)=...' tests.json newfile")
		}
		req["patch"] = args[2]
		req["tests"] = data(args[3])
	default:
		die("unknown operation")
	}
	answer := engine.Handle(req)
	if answer["ok"] == true && args[0] == "edit" {
		out, e := os.OpenFile(args[4], os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if e != nil {
			die(e.Error())
		}
		_, e = out.WriteString(answer["source"].(string))
		ce := out.Close()
		if e != nil || ce != nil {
			os.Remove(args[4])
			die("output failed")
		}
		delete(answer, "source")
		answer["file"] = args[4]
	}
	fmt.Println(string(engine.Response(answer)))
	if answer["ok"] != true {
		os.Exit(1)
	}
}
