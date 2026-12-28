package version_test

import (
	"fmt"

	"github.com/kaiiak/version"
)

func ExampleLexer() {
	tokens := version.Tokenize(">= v1.2.3-rc.1, < 2.0")
	for _, tok := range tokens {
		if tok.Type == version.TokenSpace {
			continue
		}
		fmt.Println(tok)
	}
	// Output:
	// GTE(">=")@0
	// IDENT("v")@3
	// NUMBER("1")@4
	// DOT(".")@5
	// NUMBER("2")@6
	// DOT(".")@7
	// NUMBER("3")@8
	// HYPHEN("-")@9
	// IDENT("rc")@10
	// DOT(".")@12
	// NUMBER("1")@13
	// COMMA(",")@14
	// LT("<")@16
	// NUMBER("2")@18
	// DOT(".")@19
	// NUMBER("0")@20
	// EOF@21
}

func ExampleCompare() {
	v1 := version.MustParse("v1.2.0-beta.2")
	v2 := version.MustParse("1.2.0-beta.11")
	v3 := version.MustParse("1.2")

	fmt.Println(v1.LessThan(v2))
	fmt.Println(v2.LessThan(v3))
	fmt.Println(version.MustParse("1.2.0+build.1").Equal(v3))
	// Output:
	// true
	// true
	// true
}

func ExampleSort() {
	vs := []*version.Version{
		version.MustParse("1.10.0"),
		version.MustParse("1.2.0-alpha.1"),
		version.MustParse("1.2"),
		version.MustParse("1.2.0.1"),
	}
	version.Sort(vs)
	for _, v := range vs {
		fmt.Println(v)
	}
	// Output:
	// 1.2.0-alpha.1
	// 1.2
	// 1.2.0.1
	// 1.10.0
}

func ExampleParseConstraints() {
	c := version.MustParseConstraints(">= 1.0, < 2.0, != 1.5.0")
	fmt.Println(c.Check(version.MustParse("1.2.3")))
	fmt.Println(c.Check(version.MustParse("1.5")))
	fmt.Println(c.Check(version.MustParse("2.0.0")))

	pessimistic := version.MustParseConstraints("~> 1.2")
	fmt.Println(pessimistic.Check(version.MustParse("1.9.5")))
	fmt.Println(pessimistic.Check(version.MustParse("2.0.0")))
	// Output:
	// true
	// false
	// false
	// true
	// false
}
