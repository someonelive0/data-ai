package main

import (
	"fmt"
	"math"

	"github.com/sugarme/tokenizer"
	"github.com/sugarme/tokenizer/pretrained"
	ort "github.com/yalue/onnxruntime_go"
)

const (
	modelPath      = "./bge-small-zh-v1.5/model.onnx"
	tokenizerFile  = "./bge-small-zh-v1.5/tokenizer.json"
	libOnnxRuntime = "./lib/onnxruntime.dll"
	maxSeqLen      = 512
	hiddenSize     = 512 // bge-small-zh-v1.5 输出维度
)

// GetEmbedding 输入文本，返回归一化后的 embedding
func GetEmbedding(text string, sess *ort.DynamicAdvancedSession, tk *tokenizer.Tokenizer) ([]float32, error) {
	// 截断、padding
	tk.WithTruncation(&tokenizer.TruncationParams{
		MaxLength: maxSeqLen,
		Strategy:  0,
		Stride:    int(tokenizer.LongestFirst),
	})
	// tk.WithPadding(&tokenizer.Padding{
	// 	Strategy: tokenizer.PaddingStrategyFixed,
	// 	Length:   maxSeqLen,
	// })

	enc, err := tk.EncodeSingle(text)
	if err != nil {
		return nil, err
	}
	fmt.Printf("tokens: %d: %#v\n", enc.Len(), enc)

	batchSize := int64(1)
	seqLen := int64(maxSeqLen)
	shape := ort.NewShape(batchSize, seqLen)

	inputIDs := make([]int64, maxSeqLen)
	attnMask := make([]int64, maxSeqLen)
	typeIDs := make([]int64, maxSeqLen)
	for i, v := range enc.Ids {
		inputIDs[i] = int64(v)
	}
	for i, v := range enc.AttentionMask {
		attnMask[i] = int64(v)
	}
	// BERT 风格，type_ids 全部 0
	for i := range typeIDs {
		typeIDs[i] = 0
	}

	tIDs, err := ort.NewTensor(shape, inputIDs)
	if err != nil {
		return nil, err
	}
	defer tIDs.Destroy()
	tMask, err := ort.NewTensor(shape, attnMask)
	if err != nil {
		return nil, err
	}
	defer tMask.Destroy()
	tType, err := ort.NewTensor(shape, typeIDs)
	if err != nil {
		return nil, err
	}
	defer tType.Destroy()

	// last_hidden_state: [batch, seq_len, hidden]
	outShape := ort.NewShape(batchSize, seqLen, hiddenSize)
	outTensor, err := ort.NewEmptyTensor[float32](outShape)
	if err != nil {
		return nil, err
	}
	defer outTensor.Destroy()

	err = sess.Run([]ort.ArbitraryTensor{tIDs, tMask, tType}, []ort.ArbitraryTensor{outTensor})
	if err != nil {
		return nil, err
	}

	data := outTensor.GetData()
	// CLS pooling：取第 0 个 token
	clsEmb := data[:hiddenSize]
	emb := l2Normalize(clsEmb)
	return emb, nil
}

func l2Normalize(v []float32) []float32 {
	var sum float64
	for _, f := range v {
		sum += float64(f) * float64(f)
	}
	norm := math.Sqrt(sum)
	if norm < 1e-8 {
		return v
	}
	out := make([]float32, len(v))
	for i := range v {
		out[i] = float32(float64(v[i]) / norm)
	}
	return out
}

func main() {
	// 加载 tokenizer
	tk, err := pretrained.FromFile(tokenizerFile)
	if err != nil {
		fmt.Printf("failed to load tokenizer: %v\n", err)
		return
	}

	// 初始化 ORT
	ort.SetSharedLibraryPath(libOnnxRuntime)
	if err := ort.InitializeEnvironment(); err != nil {
		panic(err)
	}
	defer ort.DestroyEnvironment()

	inputNames := []string{"input_ids", "attention_mask", "token_type_ids"}
	outputNames := []string{"last_hidden_state"}
	sess, err := ort.NewDynamicAdvancedSession(modelPath, inputNames, outputNames, nil)
	if err != nil {
		panic(fmt.Errorf("create session failed: %w", err))
	}
	defer sess.Destroy()

	text := "今天天气很好，适合出门散步"
	text = "天空呈蓝色是因为瑞利散射。"
	text = "树叶是绿色的因为叶绿素吸收红光和蓝光。"
	text = "为什么天空是蓝色的？"
	text += "为什么天空是蓝色的？" + "为什么天空是蓝色的？" + "为什么天空是蓝色的？" + "为什么天空是蓝色的？"
	emb, err := GetEmbedding(text, sess, tk)
	if err != nil {
		panic(err)
	}
	fmt.Printf("embedding dim = %d\n", len(emb))
	fmt.Printf("emb[:5] = %v\n", emb[:5])
}

// 余弦相似度辅助函数
func cosineSimilarity(a, b []float32) (float32, error) {
	if len(a) != len(b) {
		return 0, fmt.Errorf("dim mismatch")
	}
	var dot float32
	for i := range a {
		dot += a[i] * b[i]
	}
	return dot, nil
}
