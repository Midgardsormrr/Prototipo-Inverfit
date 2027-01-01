package main

import (
	"bufio"
	"fmt"
	"golang.org/x/crypto/bcrypt"
	"os"
	"strings"
)

func main() {
	fmt.Fprintln(os.Stderr, "Introduce una contraseña de al menos 16 caracteres (será visible en la terminal):")
	p, e := bufio.NewReader(os.Stdin).ReadString('\n')
	if e != nil {
		fmt.Fprintln(os.Stderr, "No se pudo leer la contraseña")
		os.Exit(1)
	}
	p = strings.TrimRight(p, "\r\n")
	if len(p) < 16 || len(p) > 72 {
		fmt.Fprintln(os.Stderr, "La contraseña debe tener entre 16 y 72 bytes")
		os.Exit(1)
	}
	h, e := bcrypt.GenerateFromPassword([]byte(p), bcrypt.DefaultCost)
	if e != nil {
		os.Exit(1)
	}
	fmt.Println(string(h))
}
