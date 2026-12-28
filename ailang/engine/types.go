// Package engine implements the syntax, validity checks and evaluation of AILang Core.
package engine

import "fmt"

type Program struct{ Funcs map[string]*Func }
type Func struct {
	Name   string
	Params []string
	Body   *Node
	Source string
	Line   int
}
type Node struct {
	Op    string
	Name  string
	Value any
	Keys  []string
	Args  []*Node
	Col   int
}
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Func    string `json:"function,omitempty"`
	Line    int    `json:"line,omitempty"`
	Col     int    `json:"column,omitempty"`
}

func (e *Error) Error() string {
	return fmt.Sprintf("%s %s %d:%d %s", e.Code, e.Func, e.Line, e.Col, e.Message)
}
