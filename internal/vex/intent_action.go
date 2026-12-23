package vex

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
)

type intentAction struct {
	params []string
	method string
	arg    ast.Expr
}

// localIntentActions finds the controller writes behind actions declared in this .gox file.
func (c *compiler) localIntentActions() map[string]map[string]intentAction {
	flowImports := map[string]bool{}
	for _, imp := range c.file.GoImports {
		if imp.Path == "govex/flow" || imp.Path == "github.com/govex-go/govex/pkg/flow" {
			alias := imp.Alias
			if alias == "" {
				alias = "flow"
			}
			flowImports[alias] = true
		}
	}
	if len(flowImports) == 0 || len(c.file.GoDecls) == 0 {
		return nil
	}
	var source strings.Builder
	source.WriteString("package app\n")
	for _, d := range c.file.GoDecls {
		source.WriteString(d.Code)
		source.WriteByte('\n')
	}
	file, err := parser.ParseFile(token.NewFileSet(), "", source.String(), 0)
	if err != nil {
		return nil
	}
	result := map[string]map[string]intentAction{}
	for _, decl := range file.Decls {
		vd, ok := decl.(*ast.GenDecl)
		if !ok || vd.Tok != token.VAR {
			continue
		}
		for _, spec := range vd.Specs {
			v := spec.(*ast.ValueSpec)
			if len(v.Names) != 1 || len(v.Values) != 1 {
				continue
			}
			call, ok := v.Values[0].(*ast.CallExpr)
			if !ok || len(call.Args) != 3 {
				continue
			}
			ctor, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || !flowImports[identifier(ctor.X)] {
				continue
			}
			switch ctor.Sel.Name {
			case "DefineWithActions", "DefineSharedWithActions":
				result[v.Names[0].Name] = readIntentFactory(call.Args[2])
			}
		}
	}
	return result
}

func readIntentFactory(expr ast.Expr) map[string]intentAction {
	fn, ok := expr.(*ast.FuncLit)
	if !ok || len(fn.Type.Params.List) != 1 || len(fn.Type.Params.List[0].Names) != 1 || len(fn.Body.List) != 1 {
		return nil
	}
	ret, ok := fn.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return nil
	}
	lit, ok := ret.Results[0].(*ast.CompositeLit)
	if !ok {
		return nil
	}
	controller := fn.Type.Params.List[0].Names[0]
	methods := make(map[string]intentAction)
	for _, elem := range lit.Elts {
		kv, ok := elem.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		if action, ok := readIntentAction(kv.Value, controller); ok {
			methods[identifier(kv.Key)] = action
		}
	}
	return methods
}

func readIntentAction(expr ast.Expr, controller *ast.Ident) (intentAction, bool) {
	fn, ok := expr.(*ast.FuncLit)
	if !ok || len(fn.Body.List) != 1 {
		return intentAction{}, false
	}
	stmt, ok := fn.Body.List[0].(*ast.ExprStmt)
	if !ok {
		return intentAction{}, false
	}
	write, ok := stmt.X.(*ast.CallExpr)
	if !ok || len(write.Args) != 1 {
		return intentAction{}, false
	}
	method, ok := write.Fun.(*ast.SelectorExpr)
	if !ok {
		return intentAction{}, false
	}
	receiver, ok := method.X.(*ast.Ident)
	if !ok || receiver.Obj == nil || receiver.Obj != controller.Obj {
		return intentAction{}, false
	}
	action := intentAction{method: method.Sel.Name, arg: write.Args[0]}
	for _, field := range fn.Type.Params.List {
		for _, param := range field.Names {
			action.params = append(action.params, param.Name)
		}
	}
	return action, true
}

// namedIntent matches arguments in a call like cart.Actions.Add(id, 2) to the controller write.
func (c *compiler) namedIntent(flow, name string, call *ast.CallExpr, event string) (flowIntent, bool) {
	action, ok := c.flowActions[flow][name]
	if !ok || len(action.params) != len(call.Args) {
		return flowIntent{}, false
	}
	args := map[string]ast.Expr{}
	for i, param := range action.params {
		arg := call.Args[i]
		literal, _ := intentOperand(arg, event)
		if literal == "" && keyExpr(arg) == "" {
			return flowIntent{}, false
		}
		args[param] = arg
	}
	return compileWrite(flow, action.method, action.arg, event, args)
}
