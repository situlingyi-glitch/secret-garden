// Package id 生成全局唯一标识。
//
// 口径（架构 §3.1）：主键由应用生成 UUIDv7（时间有序），对外单号带业务前缀+时间+随机段，
// 不依赖数据库序列，避免多实例部署时暴露写入量。
package id

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

// NewUUID 返回 RFC 9562 UUIDv7（48 位毫秒时间 + 随机位），字符串形式。
func NewUUID() string {
	var b [16]byte
	ms := uint64(time.Now().UnixMilli())
	b[0] = byte(ms >> 40)
	b[1] = byte(ms >> 32)
	b[2] = byte(ms >> 24)
	b[3] = byte(ms >> 16)
	b[4] = byte(ms >> 8)
	b[5] = byte(ms)
	if _, err := rand.Read(b[6:]); err != nil {
		// 随机源不可用属于进程级故障，退化为时间+计数保证可继续
		fillFallback(b[6:])
	}
	b[6] = (b[6] & 0x0f) | 0x70 // version 7
	b[8] = (b[8] & 0x3f) | 0x80 // variant RFC 4122

	dst := make([]byte, 36)
	hex.Encode(dst[0:8], b[0:4])
	dst[8] = '-'
	hex.Encode(dst[9:13], b[4:6])
	dst[13] = '-'
	hex.Encode(dst[14:18], b[6:8])
	dst[18] = '-'
	hex.Encode(dst[19:23], b[8:10])
	dst[23] = '-'
	hex.Encode(dst[24:36], b[10:16])
	return string(dst)
}

func fillFallback(dst []byte) {
	nanos := time.Now().UnixNano()
	for i := range dst {
		dst[i] = byte(nanos >> (8 * (i % 8)))
	}
}

// NewTxnNo 生成凭证号：TX + yyyyMMdd + 12 位随机。
func NewTxnNo(now time.Time) string {
	return "TX" + now.UTC().Format("20060102") + randomHex(6)
}

// NewLotNo 生成批次号：LOT-P/LOT-G + yyyyMMdd + 8 位随机。
func NewLotNo(bucket string, now time.Time) string {
	prefix := "LOT-P"
	if bucket == "gift" {
		prefix = "LOT-G"
	}
	return prefix + "-" + now.UTC().Format("20060102") + "-" + strings.ToUpper(randomHex(4))
}

// NewHoldNo 生成冻结单号。
func NewHoldNo(now time.Time) string {
	return "HOLD-" + now.UTC().Format("20060102") + "-" + strings.ToUpper(randomHex(4))
}

// NewRefundNo 生成退款单号。
func NewRefundNo(now time.Time) string {
	return "RF" + now.UTC().Format("20060102") + randomHex(5)
}

// NewStatementNo 生成结算单号。
func NewStatementNo(now time.Time, periodStart time.Time, countryCode string) string {
	return fmt.Sprintf("ST-%s-%s-%s", periodStart.UTC().Format("200601"), countryCode, randomHex(3))
}

// NewJTI 生成播放令牌唯一 ID。
func NewJTI() string {
	return "jti_" + randomHex(12)
}

// NewNonce 生成一次性随机串（用于试算令牌防重放）。
func NewNonce() string {
	return randomHex(8)
}

func randomHex(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		fillFallback(buf)
	}
	return hex.EncodeToString(buf)
}
