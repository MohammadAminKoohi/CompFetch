// Strict streaming validation independent of any LIBRA predictor.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"

	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
)

func main() {
	flag.Parse()
	if flag.NArg() != 1 {
		log.Fatal("usage: libra-trace-check trace.jsonl")
	}
	f, e := os.Open(flag.Arg(0))
	if e != nil {
		log.Fatal(e)
	}
	defer f.Close()
	n := 0
	if e = lt.Read(f, func(lt.Record) error { n++; return nil }); e != nil {
		log.Fatal(e)
	}
	fmt.Printf("valid_schema=%d records=%d; completeness requires collector manifest\n", lt.Version, n)
}
