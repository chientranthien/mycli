package repl

import (
	"errors"
	"reflect"
	"testing"

	"github.com/c-bata/go-prompt"
)

type fakeParser struct {
	reads [][]byte
}

func (p *fakeParser) Setup() error {
	return nil
}

func (p *fakeParser) TearDown() error {
	return nil
}

func (p *fakeParser) GetWinSize() *prompt.WinSize {
	return &prompt.WinSize{Row: 24, Col: 80}
}

func (p *fakeParser) Read() ([]byte, error) {
	if len(p.reads) == 0 {
		return nil, errors.New("no data")
	}
	b := p.reads[0]
	p.reads = p.reads[1:]
	return b, nil
}

func newTestEscapeSequenceParser(parser prompt.ConsoleParser) prompt.ConsoleParser {
	return newEscapeSequenceParser(parser, nil, nil)
}

func TestEscapeSequenceParserCombinesSplitLeftArrow(t *testing.T) {
	parser := newTestEscapeSequenceParser(&fakeParser{
		reads: [][]byte{
			{0x1b},
			{'[', 'D'},
		},
	})

	got, err := parser.Read()
	if err != nil {
		t.Fatal(err)
	}

	want := []byte{0x1b, '[', 'D'}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestEscapeSequenceParserCombinesSplitControlLeftArrow(t *testing.T) {
	parser := newTestEscapeSequenceParser(&fakeParser{
		reads: [][]byte{
			{0x1b},
			{'[', '1', ';'},
			{'5', 'D'},
		},
	})

	got, err := parser.Read()
	if err != nil {
		t.Fatal(err)
	}

	want := []byte{0x1b, '[', '1', ';', '5', 'D'}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestEscapeSequenceParserPreservesBytesAfterSequence(t *testing.T) {
	parser := newTestEscapeSequenceParser(&fakeParser{
		reads: [][]byte{
			{0x1b, '[', 'D', 'x'},
		},
	})

	got, err := parser.Read()
	if err != nil {
		t.Fatal(err)
	}

	want := []byte{0x1b, '[', 'D'}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}

	got, err = parser.Read()
	if err != nil {
		t.Fatal(err)
	}

	want = []byte{'x'}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestEscapeSequenceParserSplitsRepeatedArrowSequences(t *testing.T) {
	parser := newTestEscapeSequenceParser(&fakeParser{
		reads: [][]byte{
			{0x1b, '[', 'D', 0x1b, '[', 'D', 0x1b, '[', 'D'},
		},
	})

	want := []byte{0x1b, '[', 'D'}
	for i := 0; i < 3; i++ {
		got, err := parser.Read()
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("read %d: got %v, want %v", i, got, want)
		}
	}
}

func TestEscapeSequenceParserSplitsPlainTextBeforeArrowSequence(t *testing.T) {
	parser := newTestEscapeSequenceParser(&fakeParser{
		reads: [][]byte{
			{'x', 'y', 0x1b, '[', 'D'},
		},
	})

	got, err := parser.Read()
	if err != nil {
		t.Fatal(err)
	}

	want := []byte{'x', 'y'}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}

	got, err = parser.Read()
	if err != nil {
		t.Fatal(err)
	}

	want = []byte{0x1b, '[', 'D'}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestEscapeSequenceParserAcceptsSearchOnEnter(t *testing.T) {
	searchActive := true
	accepted := false
	parser := newEscapeSequenceParser(
		&fakeParser{reads: [][]byte{{'\n'}}},
		func() bool { return searchActive },
		func() { accepted = true },
	)

	got, err := parser.Read()
	if err != nil {
		t.Fatal(err)
	}

	if !accepted {
		t.Fatal("search was not accepted")
	}
	want := ignoreKeySequence
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
