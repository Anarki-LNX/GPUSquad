package lookup

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"strconv"
	"strings"
)

var functions = map[string]func([]float64) (float64, bool){
	"sqrt": one(math.Sqrt), "abs": one(math.Abs), "sin": one(math.Sin), "cos": one(math.Cos), "tan": one(math.Tan), "ln": one(math.Log), "log": one(math.Log10), "exp": one(math.Exp), "ceil": one(math.Ceil), "floor": one(math.Floor),
	"round": func(a []float64) (float64, bool) {
		switch len(a) {
		case 1:
			return math.Round(a[0]), true
		case 2:
			f := math.Pow(10, math.Trunc(a[1]))
			return math.Round(a[0]*f) / f, true
		}
		return 0, false
	},
	"pow": func(a []float64) (float64, bool) {
		if len(a) != 2 {
			return 0, false
		}
		return math.Pow(a[0], a[1]), true
	},
	"sum": func(a []float64) (s float64, ok bool) {
		for _, x := range a {
			s += x
		}
		return s, len(a) > 0
	},
	"min": many(math.Min), "max": many(math.Max),
}

func one(f func(float64) float64) func([]float64) (float64, bool) {
	return func(a []float64) (float64, bool) {
		if len(a) != 1 {
			return 0, false
		}
		return f(a[0]), true
	}
}

func many(f func(a, b float64) float64) func([]float64) (float64, bool) {
	return func(a []float64) (float64, bool) {
		if len(a) == 0 {
			return 0, false
		}
		r := a[0]
		for _, x := range a[1:] {
			r = f(r, x)
		}
		return r, true
	}
}

// Calculate works out a formula with + - * / % ( ) and a few functions.
func Calculate(formula string) (string, error) {
	formula = strings.TrimSpace(strings.NewReplacer("×", "*", "·", "*", "÷", "/", "−", "-", "\n", " ").Replace(formula))
	if len(formula) > 1000 {
		return "", errors.New("the formula is too long")
	}
	if strings.Contains(formula, "^") || strings.Contains(formula, "**") {
		return "", errors.New("write powers as pow(base, exponent)")
	}
	tree, err := parser.ParseExpr(formula)
	if err != nil {
		return "", errors.New("this is not a formula, write for example (12*1.5 + 3)/2 with a point in decimal numbers and several formulas with ; between them")
	}
	v, err := value(tree)
	if err != nil {
		return "", err
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "", errors.New("this has no finite result")
	}
	return strconv.FormatFloat(v, 'g', 12, 64), nil
}

const maxFormulas = 30

// Split separates several formulas in one text: at a semicolon, a new line or a
// comma outside of brackets. A comma directly between two digits is probably a
// decimal one, then nothing is separated, so that no wrong result comes out.
func Split(text string) (list []string) {
	depth, from := 0, 0
	add := func(to int) {
		if one := strings.TrimSpace(text[from:to]); one != "" {
			list = append(list, one)
		}
	}
	digit := func(i int) bool { return i >= 0 && i < len(text) && text[i] >= '0' && text[i] <= '9' }
	for i := range len(text) {
		switch text[i] {
		case '(':
			depth++
		case ')':
			depth--
		case ',', ';', '\n':
			if depth > 0 {
				continue
			}
			if text[i] == ',' && digit(i-1) && digit(i+1) {
				return nil
			}
			add(i)
			from = i + 1
		}
	}
	if add(len(text)); len(list) > maxFormulas {
		return nil
	}
	return list
}

func value(e ast.Expr) (float64, error) {
	switch x := e.(type) {
	case *ast.ParenExpr:
		return value(x.X)
	case *ast.BasicLit:
		if x.Kind == token.INT || x.Kind == token.FLOAT {
			if v, err := strconv.ParseFloat(x.Value, 64); err == nil {
				return v, nil
			}
		}
	case *ast.Ident:
		switch x.Name {
		case "pi":
			return math.Pi, nil
		case "e":
			return math.E, nil
		}
	case *ast.UnaryExpr:
		v, err := value(x.X)
		if err == nil && x.Op == token.SUB {
			return -v, nil
		}
		if err != nil || x.Op == token.ADD {
			return v, err
		}
	case *ast.BinaryExpr:
		a, err := value(x.X)
		if err != nil {
			return 0, err
		}
		b, err := value(x.Y)
		if err != nil {
			return 0, err
		}
		switch x.Op {
		case token.ADD:
			return a + b, nil
		case token.SUB:
			return a - b, nil
		case token.MUL:
			return a * b, nil
		case token.QUO:
			if b == 0 {
				return 0, errors.New("division by zero")
			}
			return a / b, nil
		case token.REM:
			return math.Mod(a, b), nil
		}
	case *ast.CallExpr:
		name, ok := x.Fun.(*ast.Ident)
		if !ok || functions[name.Name] == nil {
			break
		}
		var args []float64
		for _, a := range x.Args {
			v, err := value(a)
			if err != nil {
				return 0, err
			}
			args = append(args, v)
		}
		if v, ok := functions[name.Name](args); ok {
			return v, nil
		}
		return 0, fmt.Errorf("%s has the wrong number of values", name.Name)
	}
	return 0, errors.New("only numbers, + - * / % ( ), pi, e and the functions sqrt, pow, round, abs, min, max, sum, ln, log, exp, sin, cos, tan, floor, ceil are possible")
}
