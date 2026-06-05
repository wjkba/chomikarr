package banner

import (
	_ "embed"
	"fmt"
	"io"
)

//go:embed banner.txt
var text string

func Print(w io.Writer) {
	_, _ = fmt.Fprint(w, text)
}
