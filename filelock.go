package main

import (
	"fmt"
	"time"
)

// lockTimeout — сколько ждать, пока другой процесс допишет файл. Запись
// занимает миллисекунды, так что ожидание дольше значит, что что-то не так.
const lockTimeout = 10 * time.Second

func errLockBusy(err error) error {
	return fmt.Errorf("файл данных занят другим процессом, попробуйте ещё раз: %w", err)
}
