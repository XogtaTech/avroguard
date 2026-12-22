package avroguard_test

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/xogtatech/avro/v2/ocf"

	"github.com/xogtatech/avroguard"
)

func Example() {
	// A container file as any writer would produce it.
	var file bytes.Buffer
	enc, _ := ocf.NewEncoder(`{"type":"record","name":"row","fields":[{"name":"id","type":"long"}]}`,
		&file, ocf.WithCodec(ocf.Deflate))
	for i := int64(1); i <= 3; i++ {
		_ = enc.Encode(map[string]any{"id": i})
	}
	_ = enc.Close()

	// Zero fields take DefaultLimits; set the ones your input needs tighter.
	dec, err := avroguard.NewDecoder(&file, avroguard.Limits{MaxValueBytes: 1 << 20})
	if err != nil {
		fmt.Println(err)
		return
	}
	defer dec.Close()
	for dec.HasNext() {
		var row map[string]any
		if err := dec.Decode(&row); err != nil {
			fmt.Println(err)
			return
		}
		fmt.Println(row["id"])
	}
	if err := dec.Error(); errors.Is(err, avroguard.ErrLimit) {
		fmt.Println("refused: a limit was exceeded:", err)
	} else if err != nil {
		fmt.Println("refused:", err)
	}
	// Output:
	// 1
	// 2
	// 3
}
