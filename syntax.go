package main

import (
	"go/ast"
	"go/token"
	"go/types"
)

// syntaxClassifier resolves the syntactic role of each identifier in a Go source file.
//
// It holds role-specific maps populated during a single walk of the AST, allowing the
// classify method to perform a single O(1) lookup during the sequential token scan.
type syntaxClassifier struct {
	typeInfo       *types.Info           // maps expressions to their types
	importPos      map[token.Pos   ]bool // import path string literal positions
	funcPos        map[token.Pos   ]bool // func decl, method signature, and call positions
	fieldPos       map[token.Pos   ]bool // struct field decl and key positions
	argPos         map[token.Pos   ]bool // param and recv decl positions
	typeExprPos    map[token.Pos   ]bool // type expr positions: params, field types, type assertions
	builtinFuncPos map[token.Pos   ]bool // predeclared function positions (len, make, ...)
	builtinTypePos map[token.Pos   ]bool // predeclared type positions (string, int, error, any, comparable, ...)
	activeParams   map[types.Object]bool // maps parameter / receiver variable objects
}

// buildSyntaxClassifier walks fileAST once, populating the role-specific position
// maps used by the classify method to resolve each identifier's syntactic role.
func buildSyntaxClassifier(fileAST *ast.File, typeInfo *types.Info) (c *syntaxClassifier) {
	c = &syntaxClassifier{
		typeInfo:       typeInfo,
		importPos:      make(map[token.Pos   ]bool),
		funcPos:        make(map[token.Pos   ]bool),
		fieldPos:       make(map[token.Pos   ]bool),
		argPos:         make(map[token.Pos   ]bool),
		typeExprPos:    make(map[token.Pos   ]bool),
		builtinFuncPos: make(map[token.Pos   ]bool),
		builtinTypePos: make(map[token.Pos   ]bool),
		activeParams:   make(map[types.Object]bool),
	}

	ast.Inspect(fileAST, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.ImportSpec:    c.visitImportSpec(x)
		case *ast.InterfaceType: c.visitInterfaceType(x)
		case *ast.StructType:    c.visitStructType(x)
		case *ast.FuncDecl:      c.visitFuncDecl(x)
		case *ast.Ident:         c.visitIdent(x)
		case *ast.SelectorExpr:  c.visitSelectorExpr(x)
		case *ast.CallExpr:      c.visitCallExpr(x)
		case *ast.CompositeLit:  c.visitCompositeLit(x)
		case *ast.FuncLit:       c.visitFuncLit(x)
		case *ast.IndexExpr:     c.visitIndexExpr(x)
		case *ast.IndexListExpr: c.visitIndexListExpr(x)
		}
		return true
	})

	return
}

// classify returns the syntax CSS class for the token at the given position.
//
// It performs a pure lookup: no AST navigation or state mutation occurs.
func (c *syntaxClassifier) classify(tok token.Token, pos token.Pos) string {
	if tok.IsOperator() {
		switch tok {
		case token.LPAREN, token.RPAREN,
		     token.LBRACK, token.RBRACK,
		     token.LBRACE, token.RBRACE,
		     token.PERIOD, token.COMMA,
		     token.COLON,  token.SEMICOLON:
			return "base"
		default:
			return "oper"
		}
	}

	switch tok {

	case token.PACKAGE, token.IMPORT, token.STRUCT,   token.INTERFACE,
	     token.TYPE,    token.FUNC,   token.CONST,    token.VAR,         token.MAP,
	     token.IF,      token.ELSE,   token.FOR,      token.RANGE,
	     token.RETURN,  token.BREAK,  token.CONTINUE, token.GOTO,
	     token.SWITCH,  token.CASE,   token.DEFAULT,  token.FALLTHROUGH,
	     token.GO,      token.SELECT, token.CHAN,     token.DEFER:
		return "kw"

	case token.STRING:
		return "string"

	// tree-sitter-go captures token.CHAR (rune_literal) as @character
	// gruvbox.nvim maps @character to the same purple as @number
	case token.CHAR, token.INT, token.FLOAT, token.IMAG:
		return "number"

	case token.COMMENT:
		return "comment"

	case token.IDENT:
		// precedence: specific > generic within each color group
		// in practice, maps are disjoint for valid ASTs, so order is a tiebreaker only
		switch {
		case c.typeExprPos[pos]:    return "type"  // type references
		case c.fieldPos[pos]:       return "field" // struct field names
		case c.funcPos[pos]:        return "call"  // function & method names & calls
		case c.argPos[pos]:         return "arg"   // function & method arguments
		case c.builtinTypePos[pos]: return "type"  // string, int, error, any, comparable, ...
		case c.builtinFuncPos[pos]: return "call"  // len, cap, append, make, ...
		}

	}

	return "base"
}

func (c *syntaxClassifier) visitImportSpec(x *ast.ImportSpec) {
	c.importPos[x.Path.Pos()] = true // x.Path is guaranteed to be non-nil for parser-produced ASTs
}

func (c *syntaxClassifier) visitFuncDecl(x *ast.FuncDecl) {
	if x.Name != nil {
		c.funcPos[x.Name.NamePos] = true
	}
	c.registerFieldList(x.Recv, true)
	if x.Type != nil {
		c.registerFieldList(x.Type.Params, true)
		c.registerFieldList(x.Type.Results, false)
	}
}

func (c *syntaxClassifier) visitFuncLit(x *ast.FuncLit) {
	if x.Type != nil {
		c.registerFieldList(x.Type.Params, true)
		c.registerFieldList(x.Type.Results, false)
	}
}

func (c *syntaxClassifier) visitCompositeLit(x *ast.CompositeLit) {
	isStruct := false
	if tv, ok := c.typeInfo.Types[x]; ok {
		if u := tv.Type.Underlying(); u != nil {
			_, isStruct = u.(*types.Struct)
		}
	}

	if isStruct {
		for _, el := range x.Elts {
			if kve, ok := el.(*ast.KeyValueExpr); ok {
				if id, ok := kve.Key.(*ast.Ident); ok {
					c.fieldPos[id.NamePos] = true
				}
			}
		}
	}
}

func (c *syntaxClassifier) visitCallExpr(x *ast.CallExpr) {
	var fun *ast.Ident
	switch f := x.Fun.(type) {
	case *ast.Ident:
		fun = f
	case *ast.IndexExpr:
		fun, _ = f.X.(*ast.Ident)
	case *ast.IndexListExpr:
		fun, _ = f.X.(*ast.Ident)
	}
	if fun == nil { return }

	if obj := c.typeInfo.ObjectOf(fun); obj != nil {
		switch obj.(type) {
		case *types.TypeName:
			c.typeExprPos[fun.NamePos] = true // type casts
			return
		case *types.Var, *types.Builtin:
			return
		case *types.Func:
			c.funcPos[fun.NamePos] = true
			return
		}
	}
	c.funcPos[fun.NamePos] = true // unresolvable call targets are assumed to be functions
}

func (c *syntaxClassifier) visitIdent(x *ast.Ident) {
	if obj := c.typeInfo.ObjectOf(x); obj != nil {
		if c.activeParams[obj] {
			c.argPos[x.NamePos] = true
		}
		switch o := obj.(type) {
		case *types.Builtin:
			c.builtinFuncPos[x.NamePos] = true
		case *types.TypeName:
			if o.Pkg() == nil {
				c.builtinTypePos[x.NamePos] = true
			} else {
				c.typeExprPos[x.NamePos] = true // user-defined type reference (composite lit, return, etc)
			}
		}
	}
}

func (c *syntaxClassifier) visitSelectorExpr(x *ast.SelectorExpr) {
	if obj := c.typeInfo.ObjectOf(x.Sel); obj != nil {
		switch v := obj.(type) {
		case *types.Func:
			c.funcPos[x.Sel.NamePos] = true
		case *types.TypeName:
			c.typeExprPos[x.Sel.NamePos] = true
		case *types.Var:
			if v.IsField() {
				if v.Embedded() {
					c.typeExprPos[x.Sel.NamePos] = true
				} else {
					c.fieldPos[x.Sel.NamePos] = true
				}
			} else if c.activeParams[obj] {
				c.argPos[x.Sel.NamePos] = true
			}
		}
	}
}

func (c *syntaxClassifier) visitStructType(x *ast.StructType) {
	if x.Fields != nil {
		for _, field := range x.Fields.List {
			for _, name := range field.Names {
				if name != nil {
					c.fieldPos[name.NamePos] = true
				}
			}
		}
	}
}

func (c *syntaxClassifier) visitInterfaceType(x *ast.InterfaceType) {
	if x.Methods != nil {
		for _, method := range x.Methods.List {
			for _, name := range method.Names {
				if name != nil {
					c.funcPos[name.NamePos] = true
				}
			}
			if funcType, ok := method.Type.(*ast.FuncType); ok && funcType.Params != nil {
				for _, field := range funcType.Params.List {
					for _, name := range field.Names {
						if name != nil {
							c.argPos[name.NamePos] = true
						}
					}
				}
			}
		}
	}
}

func (c *syntaxClassifier) visitIndexExpr(x *ast.IndexExpr) {
	if id, ok := x.Index.(*ast.Ident); ok {
		if _, ok := c.typeInfo.ObjectOf(id).(*types.TypeName); ok {
			c.typeExprPos[id.Pos()] = true
		}
	}
}

func (c *syntaxClassifier) visitIndexListExpr(x *ast.IndexListExpr) {
	for _, idx := range x.Indices {
		if id, ok := idx.(*ast.Ident); ok {
			c.typeExprPos[id.Pos()] = true
		}
	}
}

// registerFieldList indexes parameter/receiver names
// and type expressions from a FieldList.
//
// If trackActive is true, declared variables are also recorded
// in activeParams for classifying variable references.
func (c *syntaxClassifier) registerFieldList(fieldList *ast.FieldList, trackActive bool) {
	if fieldList == nil { return }
	for _, field := range fieldList.List {
		for _, name := range field.Names {
			c.argPos[name.NamePos] = true
			if trackActive {
				if obj := c.typeInfo.Defs[name]; obj != nil {
					c.activeParams[obj] = true
				}
			}
		}
	}
}
