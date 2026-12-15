package main

import (
	"fmt"
	"math"

	"github.com/sugarme/tokenizer"
	"github.com/sugarme/tokenizer/pretrained"
	ort "github.com/yalue/onnxruntime_go"
)

const (
	// ONNX Runtime 1.32.0
	ONNX_RUNTIME    = "./lib/onnxruntime.dll"
	ONNX_MODEL_FILE = "./all-MiniLM-L6-v2/model.onnx"
	TOKENIZER_FILE  = "./all-MiniLM-L6-v2/tokenizer.json"
	MAX_SEQ_LEN     = 128
	useSentEmbOut   = false // true: 输出名 sentence_embedding，跳过池化
)

func main() {
	test2()

	test1()
}

func test2() error {
	// 1. 初始化 tokenizer
	tk, err := pretrained.FromFile(TOKENIZER_FILE)
	if err != nil {
		return fmt.Errorf("failed to load tokenizer: %w", err)
	}
	// defer tk.Close()

	tk.WithTruncation(&tokenizer.TruncationParams{
		MaxLength: MAX_SEQ_LEN,
		Strategy:  0,
		Stride:    int(tokenizer.LongestFirst),
	})
	// tk.WithPadding(&tokenizer.PaddingParams{
	// 	Strategy: tokenizer.PaddingStrategyFixed,
	// })

	// 2. 初始化 ORT
	ort.SetSharedLibraryPath(ONNX_RUNTIME)
	if err := ort.InitializeEnvironment(); err != nil {
		panic(err)
	}
	defer ort.DestroyEnvironment()

	// 区分输出
	var inputNames = []string{"input_ids", "attention_mask", "token_type_ids"}
	var outputNames []string
	if useSentEmbOut {
		outputNames = []string{"sentence_embedding"}
	} else {
		outputNames = []string{"last_hidden_state"}
	}

	sess, err := ort.NewDynamicAdvancedSession(ONNX_MODEL_FILE, inputNames, outputNames, nil)
	if err != nil {
		panic(fmt.Errorf("create session failed: %w", err))
	}
	defer sess.Destroy()

	// text := "hello world, this is a test sentence"
	text := "天空呈蓝色是因为瑞利散射。"
	enc, err := tk.EncodeSingle(text)
	if err != nil {
		panic(err)
	}
	fmt.Printf("tokens: %d: %v\n", enc.Len(), enc)

	// 构造输入 tensor
	batchSize := int64(1)
	seqLen := int64(MAX_SEQ_LEN)
	shape := ort.NewShape(batchSize, seqLen)

	inputIDs := make([]int64, MAX_SEQ_LEN)
	attnMask := make([]int64, MAX_SEQ_LEN)
	typeIDs := make([]int64, MAX_SEQ_LEN)
	for i, id := range enc.Ids {
		inputIDs[i] = int64(id)
	}
	for i, m := range enc.AttentionMask {
		attnMask[i] = int64(m)
	}
	for i := range enc.Ids {
		typeIDs[i] = 0
	}

	tIDs, _ := ort.NewTensor(shape, inputIDs)
	tMask, _ := ort.NewTensor(shape, attnMask)
	tType, _ := ort.NewTensor(shape, typeIDs)
	defer tIDs.Destroy()
	defer tMask.Destroy()
	defer tType.Destroy()

	var emb []float32
	if useSentEmbOut {
		// 直接输出 sentence_embedding，shape [1,384]
		outShape := ort.NewShape(batchSize, 384)
		outTensor, err := ort.NewEmptyTensor[float32](outShape)
		if err != nil {
			panic(err)
		}
		defer outTensor.Destroy()
		err = sess.Run([]ort.ArbitraryTensor{tIDs, tMask, tType}, []ort.ArbitraryTensor{outTensor})
		if err != nil {
			panic(err)
		}
		emb = outTensor.GetData()
	} else {
		// last_hidden_state: [1, seq_len, 384]
		outShape := ort.NewShape(batchSize, seqLen, 384)
		outTensor, err := ort.NewEmptyTensor[float32](outShape)
		if err != nil {
			panic(err)
		}
		defer outTensor.Destroy()
		err = sess.Run([]ort.ArbitraryTensor{tIDs, tMask, tType}, []ort.ArbitraryTensor{outTensor})
		if err != nil {
			panic(err)
		}
		emb = meanPooling(outTensor.GetData(), attnMask, int(MAX_SEQ_LEN), 384)
	}

	emb = l2Normalize(emb)
	fmt.Printf("embedding length: %d\n", len(emb))
	fmt.Printf("emb[0:5]: %v\n", emb[:5])

	return nil
}

// meanPooling: 按 attention_mask 做加权平均
func meanPooling(data []float32, mask []int64, seqLen, hiddenSize int) []float32 {
	sum := make([]float32, hiddenSize)
	var total float32 = 0
	for i := 0; i < seqLen; i++ {
		if mask[i] == 0 {
			continue
		}
		total += 1
		offset := i * hiddenSize
		for j := 0; j < hiddenSize; j++ {
			sum[j] += data[offset+j]
		}
	}
	if total == 0 {
		return sum
	}
	for j := range sum {
		sum[j] /= total
	}
	return sum
}

// l2Normalize
func l2Normalize(v []float32) []float32 {
	var sum float64
	for _, f := range v {
		sum += float64(f) * float64(f)
	}
	norm := math.Sqrt(sum)
	if norm == 0 {
		return v
	}
	out := make([]float32, len(v))
	for i := range v {
		out[i] = float32(float64(v[i]) / norm)
	}
	return out
}

func test1() {
	// 1. 设置共享库路径，按需修改
	ort.SetSharedLibraryPath(ONNX_RUNTIME)
	if err := ort.InitializeEnvironment(); err != nil {
		panic(err)
	}
	defer ort.DestroyEnvironment()

	modelPath := ONNX_MODEL_FILE
	inputNames := []string{"input_ids", "attention_mask", "token_type_ids"}
	outputNames := []string{"last_hidden_state"} // - `outputNames: {"last_hidden_state"}` → 输出 3 维，自己写 pooling；
	// outputNames := []string{"sentence_embedding"} //- `outputNames: {"sentence_embedding"}` → 输出 2 维句子向量，省去后处理代码。

	sess, err := ort.NewDynamicAdvancedSession(modelPath, inputNames, outputNames, nil)
	if err != nil {
		panic(err)
	}
	defer sess.Destroy()

	// 这里你要自己分词，构造 []int64 的 ids、mask、type_ids
	// 示例：假设已经得到一批 token id
	seqLen := 16
	batch := 1
	ids := make([]int64, batch*seqLen)
	mask := make([]int64, batch*seqLen)
	typeIds := make([]int64, batch*seqLen)

	shape := ort.NewShape(int64(batch), int64(seqLen))
	tIds, _ := ort.NewTensor(shape, ids)
	tMask, _ := ort.NewTensor(shape, mask)
	tType, _ := ort.NewTensor(shape, typeIds)
	defer tIds.Destroy()
	defer tMask.Destroy()
	defer tType.Destroy()

	// 输出：[batch, seq_len, 384]
	outShape := ort.NewShape(int64(batch), int64(seqLen), 384)
	outTensor, _ := ort.NewEmptyTensor[float32](outShape)
	defer outTensor.Destroy()

	err = sess.Run([]ort.ArbitraryTensor{tIds, tMask, tType}, []ort.ArbitraryTensor{outTensor})
	if err != nil {
		panic(err)
	}

	tokenEmb := outTensor.GetData()
	// 在这里实现 mean pooling + normalize
	fmt.Println("got token embedding length:", len(tokenEmb))
	fmt.Println("token embedding shape:", outTensor.GetShape())
	// fmt.Println("token embedding:", tokenEmb)
}
