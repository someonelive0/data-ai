package main

import (
	"embed"
	"io"
	"log"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"gopkg.in/natefinch/lumberjack.v2"
)

// Wails uses Go's `embed` package to embed the frontend files into the binary.
// Any files in the frontend/dist folder will be embedded into the binary and
// made available to the frontend.
// See https://pkg.go.dev/embed for more information.

//go:embed all:frontend/dist
var assets embed.FS

func init() {
	// Register a custom event whose associated data type is string.
	// This is not required, but the binding generator will pick up registered events
	// and provide a strongly typed JS/TS API for them.
	application.RegisterEvent[string]("time")

	Chdir2PrgPath()
}

// main function serves as the application's entry point. It initializes the application, creates a window,
// and starts a goroutine that emits a time-based event every second. It subsequently runs the application and
// logs any error that might occur.
func main() {

	// Create a new Wails application by providing the necessary options.
	// Variables 'Name' and 'Description' are for application metadata.
	// 'Assets' configures the asset server with the 'FS' variable pointing to the frontend files.
	// 'Bind' is a list of Go struct instances. The frontend has access to the methods of these instances.
	// 'Mac' options tailor the application when running an macOS.
	app := application.New(application.Options{
		Name:        "data-ai",
		Description: "A demo of using raw HTML & CSS",
		Services:    []application.Service{
			// application.NewService(&GreetService{}),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		Windows: application.WindowsOptions{
			// WebView2 browser flags (apply to ALL windows)
			EnabledFeatures:       []string{"msWebView2EnableDraggableRegions"}, // EnabledFeatures - 要启用的 WebView2 功能标志
			DisabledFeatures:      []string{"msExperimentalFeature"},            // 要禁用的 WebView2 功能标志
			AdditionalBrowserArgs: []string{"--remote-debugging-port=9222"},     // Chromium 命令行参数

			// Other Windows options
			WndClass:                      "DataAIClass",
			WebviewUserDataPath:           "", // Default: %APPDATA%\[BinaryName.exe]
			WebviewBrowserPath:            "", // Default: system WebView2
			DisableQuitOnLastWindowClosed: false,
		},

		LogLevel: slog.LevelDebug,
		Logger:   InitLog(),
	})
	app.RegisterService(application.NewService(&GreetService{app: app}))

	// Create a new window with the necessary options.
	// 'Title' is the title of the window.
	// 'Mac' options tailor the window when running on macOS.
	// 'BackgroundColour' is the background colour of the window.
	// 'URL' is the URL that will be loaded into the webview.
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "Data AI",
		// Window sized to the golden ratio (1000 / 618 ≈ 1.618).
		Width:     1000,
		Height:    618,
		MinWidth:  800,
		MinHeight: 600,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 50,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(6, 7, 15),
		URL:              "/",
	})

	// Create a goroutine that emits an event containing the current time every second.
	// The frontend can listen to this event and update the UI accordingly.
	go func() {
		for {
			now := time.Now().Format(time.RFC1123)
			app.Event.Emit("time", now)
			time.Sleep(time.Second)
		}
	}()

	// Run the application. This blocks until the application has been exited.
	err := app.Run()

	// If an error occurred while running the application, log it and exit.
	if err != nil {
		log.Fatal(err)
	}
}

const LOG_FILE = "data-ai.log"

// InitLog 初始化并返回一个结构化日志记录器
// 配置日志输出到文件和控制台，并设置日志轮转策略
func InitLog() *slog.Logger {
	// log_writer 配置日志文件写入器，使用 lumberjack 实现日志轮转
	log_writer := &lumberjack.Logger{
		Filename:   LOG_FILE, // 日志文件路径
		LocalTime:  true,     // 使用本地时间作为日志时间戳
		MaxSize:    10,       // Maximum file size (in MB) before log rotation
		MaxAge:     60,       // Maximum number of days to retain old files
		MaxBackups: 1,        // Maximum number of old files to retain
		Compress:   false,
	}

	var log_opts *slog.HandlerOptions // = &slog.HandlerOptions{AddSource: true}
	log_handler := slog.NewTextHandler(io.MultiWriter(log_writer, os.Stdout), log_opts)
	logger := slog.New(log_handler)

	return logger
}

func Chdir2PrgPath() (string, error) {
	file, err := exec.LookPath(os.Args[0])
	if err != nil {
		return "", err
	}
	path, err := filepath.Abs(file)
	if err != nil {
		return "", err
	}
	index := strings.LastIndex(path, string(os.PathSeparator))
	ret := path[:index]
	os.Chdir(ret)
	return ret, nil
}
