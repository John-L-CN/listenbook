// DeepSeekHashV1 PoW（跳过第 0 轮的 Keccak-f[1600]）。
//
// 移植自私有仓库 John-L-CN/llm-web-reverse（MIT License, Copyright (c) 2026 John-L-CN）
// examples/deepseek_pow.py，校准提交 c08f4f44d2fcca48d593b8e71b88efc05b609029。
// 算法说明参考 shaohuahuawww/deepseek-pow（MIT），详见 THIRD_PARTY_NOTICES.md。

package llmreverse

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/bits"
	"strconv"
	"strings"
)

var deepSeekRC = [24]uint64{
	0x0000000000000001, 0x0000000000008082, 0x800000000000808A, 0x8000000080008000,
	0x000000000000808B, 0x0000000080000001, 0x8000000080008081, 0x8000000000008009,
	0x000000000000008A, 0x0000000000000088, 0x0000000080008009, 0x000000008000000A,
	0x000000008000808B, 0x800000000000008B, 0x8000000000008089, 0x8000000000008003,
	0x8000000000008002, 0x8000000000000080, 0x000000000000800A, 0x800000008000000A,
	0x8000000080008081, 0x8000000000008080, 0x0000000080000001, 0x8000000080008008,
}

var deepSeekRHO = [25]int{
	0, 1, 62, 28, 27,
	36, 44, 6, 55, 20,
	3, 10, 43, 25, 39,
	41, 45, 15, 21, 8,
	18, 2, 61, 56, 14,
}

const deepSeekRate = 136

func keccakF23(a *[25]uint64) {
	for rnd := 1; rnd < 24; rnd++ {
		var c, d [5]uint64
		for x := 0; x < 5; x++ {
			c[x] = a[x] ^ a[x+5] ^ a[x+10] ^ a[x+15] ^ a[x+20]
		}
		for x := 0; x < 5; x++ {
			d[x] = c[(x+4)%5] ^ bits.RotateLeft64(c[(x+1)%5], 1)
		}
		for y := 0; y < 5; y++ {
			for x := 0; x < 5; x++ {
				a[x+5*y] ^= d[x]
			}
		}
		var b [25]uint64
		for y := 0; y < 5; y++ {
			for x := 0; x < 5; x++ {
				idx := x + 5*y
				nx := y
				ny := (2*x + 3*y) % 5
				b[nx+5*ny] = bits.RotateLeft64(a[idx], deepSeekRHO[idx])
			}
		}
		for y := 0; y < 5; y++ {
			for x := 0; x < 5; x++ {
				a[x+5*y] = b[x+5*y] ^ (^b[(x+1)%5+5*y] & b[(x+2)%5+5*y])
			}
		}
		a[0] ^= deepSeekRC[rnd]
	}
}

func absorbDeepSeekBlock(state *[25]uint64, block []byte) {
	for i := 0; i < len(block); i++ {
		state[i/8] ^= uint64(block[i]) << (uint(i%8) * 8)
	}
}

// DeepSeekHashV1 计算 DeepSeek 定制 SHA3-256（rate=136、padding 0x06/0x80、23 轮 Keccak-f）。
func DeepSeekHashV1(data []byte) []byte {
	var state [25]uint64
	fullLen := (len(data) / deepSeekRate) * deepSeekRate
	for off := 0; off < fullLen; off += deepSeekRate {
		absorbDeepSeekBlock(&state, data[off:off+deepSeekRate])
		keccakF23(&state)
	}
	var buf [deepSeekRate]byte
	rem := data[fullLen:]
	copy(buf[:], rem)
	buf[len(rem)] = 0x06
	buf[deepSeekRate-1] |= 0x80
	absorbDeepSeekBlock(&state, buf[:])
	keccakF23(&state)

	out := make([]byte, 32)
	for i := 0; i < 4; i++ {
		lane := state[i]
		for j := 0; j < 8; j++ {
			out[i*8+j] = byte(lane >> (uint(j) * 8))
		}
	}
	return out
}

// PoWChallenge 对应 create_pow_challenge 返回的 data.biz_data.challenge。
type PoWChallenge struct {
	Algorithm  string `json:"algorithm"`
	Challenge  string `json:"challenge"`
	Salt       string `json:"salt"`
	ExpireAt   int64  `json:"expire_at"`
	Difficulty int64  `json:"difficulty"`
	Signature  string `json:"signature"`
}

// SolvePoW 在 [0, min(max(difficulty,1), 10000000)) 内枚举 nonce 使哈希等于目标 challenge。
func SolvePoW(ctx context.Context, challengeHex, salt string, expireAt, difficulty int64) (int64, error) {
	challengeHex = strings.TrimSpace(challengeHex)
	if len(challengeHex) != 64 {
		return 0, errors.New("DeepSeek PoW challenge 必须是 64 位 hex")
	}
	target, err := hex.DecodeString(challengeHex)
	if err != nil || len(target) != 32 {
		return 0, errors.New("DeepSeek PoW challenge 不是合法的 32 字节 hex")
	}
	limit := difficulty
	if limit < 1 {
		limit = 1
	}
	if limit > 10_000_000 {
		limit = 10_000_000
	}
	prefix := []byte(strings.TrimSpace(salt) + "_" + strconv.FormatInt(expireAt, 10) + "_")
	for nonce := int64(0); nonce < limit; nonce++ {
		if nonce&1023 == 0 && ctx.Err() != nil {
			return 0, ctx.Err()
		}
		input := make([]byte, 0, len(prefix)+20)
		input = append(input, prefix...)
		input = strconv.AppendInt(input, nonce, 10)
		if bytes.Equal(DeepSeekHashV1(input), target) {
			return nonce, nil
		}
	}
	return 0, errors.New("DeepSeek PoW 在限定次数内没有找到解")
}

// BuildChatPoWHeader 构造聊天 completion 用的 x-ds-pow-response（标准 Base64 JSON）。
func BuildChatPoWHeader(ctx context.Context, ch PoWChallenge, targetPath string) (string, error) {
	if ch.Challenge == "" || ch.Salt == "" || ch.ExpireAt == 0 {
		return "", errors.New("DeepSeek PoW challenge 缺字段（challenge/salt/expire_at）")
	}
	answer, err := SolvePoW(ctx, ch.Challenge, ch.Salt, ch.ExpireAt, ch.Difficulty)
	if err != nil {
		return "", err
	}
	algo := ch.Algorithm
	if algo == "" {
		algo = "DeepSeekHashV1"
	}
	payload := struct {
		Algorithm  string `json:"algorithm"`
		Challenge  string `json:"challenge"`
		Salt       string `json:"salt"`
		Answer     int64  `json:"answer"`
		Signature  string `json:"signature"`
		TargetPath string `json:"target_path"`
	}{
		Algorithm:  algo,
		Challenge:  ch.Challenge,
		Salt:       ch.Salt,
		Answer:     answer,
		Signature:  ch.Signature,
		TargetPath: targetPath,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("序列化 PoW 失败: %w", err)
	}
	return base64.StdEncoding.EncodeToString(raw), nil
}
