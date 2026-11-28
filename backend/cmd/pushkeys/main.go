// Generate VAPID credentials into a new private env file; never print secrets.
package main

import (
	"flag"
	"fmt"
	webpush "github.com/SherClockHolmes/webpush-go"
	"os"
)

func main() {
	out := flag.String("out", "", "New private .secrets.env file (must not exist)")
	flag.Parse()
	if *out == "" {
		fmt.Fprintln(os.Stderr, "Specify -out for a new private file")
		os.Exit(1)
	}
	private, public, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		panic(err)
	}
	file, err := os.OpenFile(*out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		panic(err)
	}
	defer file.Close()
	if _, err = fmt.Fprintf(file, "VAPID_PRIVATE_KEY=%s\nVAPID_PUBLIC_KEY=%s\nVAPID_SUBJECT=mailto:famigonoreply@yandex.ru\n", private, public); err != nil {
		panic(err)
	}
	fmt.Println("VAPID credentials saved to the specified private file")
}
