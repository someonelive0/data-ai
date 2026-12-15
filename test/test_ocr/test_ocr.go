package main

import (
	"fmt"
	"log"

	ocr "github.com/getcharzp/go-ocr"
	"github.com/getcharzp/go-ocr/paddle"
	"github.com/up-zero/gotool/imageutil"
)

func main() {
	img2txt("./test.jpg")
	fmt.Println("test.jpg done")
	img2txt("captcha_det.png")
	fmt.Println("captcha_det.png done")
}

func img2txt(imagePath string) {
	// Configure these paths for your environment
	config := paddle.Config{
		OnnxRuntimeLibPath: "./lib/onnxruntime.dll",
		DetModelPath:       "./paddle_weights/det.onnx",
		RecModelPath:       "./paddle_weights/rec.onnx",
		DictPath:           "./paddle_weights/dict.txt",
		// ThreadCount: 4, // (optional) number of parallel recognition sessions, defaults to 1
	}

	// Initialize the engine (the returned value implements the ocr.Engine interface)
	var engine ocr.Engine
	engine, err := paddle.NewEngine(config)
	if err != nil {
		log.Fatalf("failed to create OCR engine: %v\n", err)
	}
	defer engine.Destroy()

	// Open the image
	// imagePath := "./test.jpg"
	img, err := imageutil.Open(imagePath)
	if err != nil {
		log.Fatalf("failed to load image: %v\n", err)
	}

	// Run OCR
	results, err := engine.RunOCR(img)
	if err != nil {
		log.Fatalf("failed to run OCR: %v\n", err)
	}
	for _, result := range results {
		log.Printf("result: %v\n", result)
	}
}
