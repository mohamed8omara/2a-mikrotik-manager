// 2A MikroTik Manager — برنامج كروت الهوت سبوت لشبكة 2A.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"2a-hotspot-cards/internal/web"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8765", "عنوان الواجهة المحلية")
	dataDir := flag.String("data", "", "مجلد البيانات (افتراضي: data جنب البرنامج)")
	noBrowser := flag.Bool("no-browser", false, "مايفتحش المتصفح تلقائيًا")
	flag.Parse()

	dir := *dataDir
	if dir == "" {
		dir = defaultDataDir()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fmt.Println("تعذر إنشاء مجلد البيانات:", err)
		os.Exit(1)
	}

	app, err := web.New(dir)
	if err != nil {
		fmt.Println("تعذر تشغيل البرنامج:", err)
		os.Exit(1)
	}

	srv := &http.Server{
		Addr:              *addr,
		Handler:           app.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		fmt.Printf("تعذر فتح البورت %s: %v\n", *addr, err)
		fmt.Println("لو البرنامج شغال بالفعل، اقفل النسخة التانية أو غيّر البورت بـ -addr")
		os.Exit(1)
	}

	url := "http://" + *addr + "/"
	fmt.Println("──────────────────────────────────────────────")
	fmt.Println("  2A MikroTik Manager  v" + web.Version)
	fmt.Println("  الواجهة:", url)
	fmt.Println("  البيانات:", dir)
	fmt.Println("  اقفل الشاشة دي عشان توقف البرنامج (أو Ctrl+C)")
	fmt.Println("──────────────────────────────────────────────")

	if !*noBrowser {
		go func() {
			time.Sleep(500 * time.Millisecond)
			openBrowser(url)
		}()
	}

	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Println("الخادم وقف:", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	srv.Shutdown(ctx)
	app.Store.Close()
	fmt.Println("تم إيقاف البرنامج.")
}

// defaultDataDir puts the data folder next to the executable so the program can
// be moved anywhere on the laptop and keep its cards.
func defaultDataDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "data"
	}
	return filepath.Join(filepath.Dir(exe), "data")
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}
