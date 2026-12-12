package inplace

import (
	"errors"
	"io"
	"os"
)

var ErrChanged = errors.New("the file does not hold the text that was read")

func Replace(file *os.File, old, new string) error {
	held, err := io.ReadAll(io.LimitReader(file, int64(len(old))+1))
	if err != nil {
		return err
	}
	if string(held) != old {
		return ErrChanged
	}

	// Write before the truncate, so that a failed write never leaves an empty file.
	if _, err := file.WriteAt([]byte(new), 0); err != nil {
		return err
	}
	return file.Truncate(int64(len(new)))
}
