package checker

// Check считает сборку успешной, если загруженный файл не пустой.
func Check(data []byte) (bool, []string) {
	if len(data) == 0 {
		return false, []string{"Файл пустой: размер равен 0 байт."}
	}
	return true, []string{"Файл не пустой: размер больше 0 байт."}
}
