// Package captcha 生成后台登录图形验证码（4 位，去除易混淆字符），
// 并以一次性方式存取 Session。验证码不区分大小写、5 分钟过期。
package captcha

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"math/big"
	"strings"
	"time"

	"github.com/baibanser/risego/v2/session"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

const (
	// Length 验证码位数。
	Length = 4
	// TTL 验证码有效期。
	TTL = 5 * time.Minute

	charset   = "23456789abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ"
	codeKey   = "admin_captcha_code"
	expireKey = "admin_captcha_expire"

	width  = 120
	height = 40
)

// Generate 生成验证码字符与 PNG data URL（不含 Session 存储）。
func Generate() (code, dataURL string, err error) {
	var sb strings.Builder
	for i := 0; i < Length; i++ {
		n, rerr := rand.Int(rand.Reader, big.NewInt(int64(len(charset))))
		if rerr != nil {
			return "", "", rerr
		}
		sb.WriteByte(charset[n.Int64()])
	}
	code = sb.String()
	img, err := render(code)
	if err != nil {
		return "", "", err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return "", "", err
	}
	return code, "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

func render(code string) (image.Image, error) {
	// 先在 48×20 的小图上逐字符绘制，再放大到 120×40，保证 basicfont 清晰可读。
	small := image.NewRGBA(image.Rect(0, 0, 48, 20))
	drawUniform(small, color.RGBA{R: 246, G: 248, B: 252, A: 255})
	for i := 0; i < len(code); i++ {
		col := randomColor(40, 130)
		d := &font.Drawer{
			Dst:  small,
			Src:  image.NewUniform(col),
			Face: basicfont.Face7x13,
			Dot:  fixed.P(4+i*10, 15+randomInt(5)-2),
		}
		d.DrawString(string(code[i]))
	}

	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	xdraw.BiLinear.Scale(dst, dst.Bounds(), small, small.Bounds(), xdraw.Over, nil)

	// 干扰线
	for i := 0; i < 5; i++ {
		drawLine(dst, randomInt(width), randomInt(height), randomInt(width), randomInt(height), randomColor(120, 200))
	}
	// 噪点
	for i := 0; i < 90; i++ {
		x, y := randomInt(width), randomInt(height)
		dst.SetRGBA(x, y, randomColor(100, 220))
	}
	return dst, nil
}

func drawUniform(img *image.RGBA, c color.RGBA) {
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			img.SetRGBA(x, y, c)
		}
	}
}

func randomInt(n int) int {
	if n <= 1 {
		return 0
	}
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0
	}
	return int(v.Int64())
}

func randomColor(min, max int) color.RGBA {
	span := max - min
	if span <= 0 {
		span = 1
	}
	return color.RGBA{
		R: uint8(min + randomInt(span)),
		G: uint8(min + randomInt(span)),
		B: uint8(min + randomInt(span)),
		A: 255,
	}
}

// drawLine 用 Bresenham 画线（避免为少量干扰线引入额外依赖）。
func drawLine(img *image.RGBA, x0, y0, x1, y1 int, c color.RGBA) {
	dx, dy := abs(x1-x0), abs(y1-y0)
	sx, sy := 1, 1
	if x0 > x1 {
		sx = -1
	}
	if y0 > y1 {
		sy = -1
	}
	err := dx - dy
	for {
		if image.Pt(x0, y0).In(img.Bounds()) {
			img.SetRGBA(x0, y0, c)
		}
		if x0 == x1 && y0 == y1 {
			return
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x0 += sx
		}
		if e2 < dx {
			err += dx
			y0 += sy
		}
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// Store 将验证码与过期时间写入 Session。
func Store(s *session.Session, code string, expireAt time.Time) {
	if s == nil {
		return
	}
	s.Set(codeKey, code)
	s.Set(expireKey, expireAt.Unix())
}

// VerifyAndConsume 校验并立即删除验证码（一次性，防重放）；不区分大小写。
func VerifyAndConsume(s *session.Session, input string, now time.Time) bool {
	if s == nil {
		return false
	}
	code := s.GetString(codeKey)
	expire := s.GetInt64(expireKey)
	s.Delete(codeKey)
	s.Delete(expireKey)
	if code == "" || expire == 0 || now.Unix() > expire {
		return false
	}
	got := strings.ToUpper(strings.TrimSpace(input))
	want := strings.ToUpper(strings.TrimSpace(code))
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

// Clear 清除当前会话中的验证码（刷新/重新生成前调用）。
func Clear(s *session.Session) {
	if s == nil {
		return
	}
	s.Delete(codeKey)
	s.Delete(expireKey)
}
