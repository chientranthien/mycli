package repl

import (
	"bytes"
	"time"

	"github.com/c-bata/go-prompt"
)

const escapeSequenceReadTimeout = 30 * time.Millisecond

var ignoreKeySequence = []byte{0x1b, '[', 'E'}

type escapeSequenceParser struct {
	prompt.ConsoleParser
	pending          []byte
	acceptSearchFunc func()
	searchActiveFunc func() bool
}

func newEscapeSequenceParser(
	parser prompt.ConsoleParser,
	searchActiveFunc func() bool,
	acceptSearchFunc func(),
) prompt.ConsoleParser {
	return &escapeSequenceParser{
		ConsoleParser:    parser,
		searchActiveFunc: searchActiveFunc,
		acceptSearchFunc: acceptSearchFunc,
	}
}

func (p *escapeSequenceParser) Read() ([]byte, error) {
	for len(p.pending) == 0 {
		b, err := p.ConsoleParser.Read()
		if err != nil || len(b) == 0 {
			return b, err
		}
		p.pending = append(p.pending, b...)
	}

	return p.readToken(), nil
}

func (p *escapeSequenceParser) readToken() []byte {
	if p.searchActiveFunc != nil && p.searchActiveFunc() && isEnterKey(p.pending) {
		if p.acceptSearchFunc != nil {
			p.acceptSearchFunc()
		}
		p.consumePending(1)
		return ignoreKeySequence
	}
	if p.pending[0] != 0x1b {
		return p.readPlainToken()
	}
	return p.readEscapeSequence()
}

func isEnterKey(b []byte) bool {
	return len(b) > 0 && (b[0] == '\r' || b[0] == '\n')
}

func (p *escapeSequenceParser) readPlainToken() []byte {
	n := bytes.IndexByte(p.pending, 0x1b)
	if n < 0 {
		return p.consumePending(len(p.pending))
	}
	return p.consumePending(n)
}

func (p *escapeSequenceParser) readEscapeSequence() []byte {
	deadline := time.Now().Add(escapeSequenceReadTimeout)
	for {
		if n := escapeSequenceLength(p.pending); n > 0 {
			return p.consumePending(n)
		}

		if time.Now().After(deadline) {
			return p.consumePending(len(p.pending))
		}

		next, err := p.ConsoleParser.Read()
		if err != nil || len(next) == 0 {
			time.Sleep(time.Millisecond)
			continue
		}
		p.pending = append(p.pending, next...)
	}
}

func (p *escapeSequenceParser) consumePending(n int) []byte {
	b := p.pending[:n]
	p.pending = p.pending[n:]
	return b
}

func escapeSequenceLength(b []byte) int {
	if len(b) == 0 || b[0] != 0x1b {
		return len(b)
	}
	if len(b) == 1 {
		return 0
	}

	switch b[1] {
	case '[':
		return csiSequenceLength(b)
	case 'O':
		if len(b) >= 3 {
			return 3
		}
		return 0
	default:
		return 2
	}
}

func csiSequenceLength(b []byte) int {
	if len(b) < 3 {
		return 0
	}
	if b[2] == '[' {
		if len(b) >= 4 {
			return 4
		}
		return 0
	}
	for i := 2; i < len(b); i++ {
		if b[i] >= 0x40 && b[i] <= 0x7e {
			return i + 1
		}
	}
	return 0
}
