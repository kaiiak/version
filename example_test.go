package version_test

import (
	"fmt"

	"github.com/kaiiak/version"
)

func ExampleParse() {
	v := version.MustParse("v1.2.3-rc.1+build.42")
	fmt.Println(v.String())
	fmt.Println(v.Major(), v.Minor(), v.Patch())
	for _, id := range v.PrereleaseIdents() {
		num, ok := id.Uint64()
		fmt.Printf("%s numeric=%v num=%d(%v)\n", id.Raw(), id.IsNumeric(), num, ok)
	}
	// Output:
	// 1.2.3-rc.1+build.42
	// 1 2 3
	// rc numeric=false num=0(false)
	// 1 numeric=true num=1(true)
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
