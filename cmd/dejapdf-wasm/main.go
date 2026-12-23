//go:build js && wasm

// Copyright (c) 2026 Deepak Vaid
// SPDX-License-Identifier: MIT

// Browser entry point. The caller should run this inside a Web Worker so
// conversion does not block the UI. No files are read or written by Go.
package main

import (
	"bytes"
	"fmt"
	"syscall/js"
	"time"

	"github.com/sergev/dejapdf/internal/convert"
	"github.com/sergev/dejapdf/internal/djvu"
	"github.com/sergev/dejapdf/internal/progress"
)

const maxInput = 128 << 20

func convertBytes(_ js.Value, args []js.Value) (result any) {
	defer func() {
		if r := recover(); r != nil {
			result = map[string]any{"error": fmt.Sprintf("Conversion failed: %v", r)}
		}
	}()
	if len(args) == 0 || !args[0].InstanceOf(js.Global().Get("Uint8Array")) {
		return map[string]any{"error": "Expected a Uint8Array"}
	}
	n := args[0].Get("byteLength").Int()
	if n == 0 || n > maxInput {
		return map[string]any{"error": "Choose a nonempty DjVu file no larger than 128 MiB."}
	}
	data := make([]byte, n)
	js.CopyBytesToGo(data, args[0])
	doc, err := djvu.Parse(data, nil)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	var meter *progress.Meter
	if len(args) > 1 && args[1].Type() == js.TypeFunction {
		last := time.Time{}
		var count int
		meter = progress.New(func(s progress.Status) {
			if s.Count == s.Of || s.Count != count || time.Since(last) > 100*time.Millisecond {
				args[1].Invoke(map[string]any{"phase": s.Phase, "fraction": s.Frac, "completed": s.Count, "total": s.Of})
				last, count = time.Now(), s.Count
			}
		})
	}
	var out bytes.Buffer
	// A malformed page is an error, rather than a silently omitted page.
	if err := convert.Convert(doc, &out, convert.Options{
		Producer: "dejapdf (browser)", Meter: meter,
	}); err != nil {
		return map[string]any{"error": err.Error()}
	}
	meter.Finish()
	resultBytes := js.Global().Get("Uint8Array").New(out.Len())
	js.CopyBytesToJS(resultBytes, out.Bytes())
	return map[string]any{"pdf": resultBytes, "pages": len(doc.Pages)}
}

func main() {
	fn := js.FuncOf(convertBytes)
	defer fn.Release()
	js.Global().Set("dejapdfConvert", fn)
	select {}
}
