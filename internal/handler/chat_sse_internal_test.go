package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/service"
)

// 终态帧（done/error）发出后，askCore/continueCore 仍需执行 defer 收尾
// （释放会话 Ask 互斥锁、消息生成占位与心跳）最后才 close(events)。
// writeSSE 必须等 events 关闭后再返回，保证 HTTP 响应结束晚于服务端锁释放：
// 否则客户端收到完整 200 SSE 立即发起下一轮同会话 Ask 会撞 422 互斥拒绝。
func TestWriteSSEWaitsForChannelCloseAfterTerminalEvent(t *testing.T) {
	gin.SetMode(gin.TestMode)

	for _, terminalType := range []string{"done", "error"} {
		t.Run(terminalType, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			// unbuffered channel：每次 send 完成都是与 writeSSE 接收的确定性会合点。
			events := make(chan service.ChatEvent)
			releaseClose := make(chan struct{})
			stopProducer := make(chan struct{})
			secondConsumed := make(chan struct{})
			producerDone := make(chan struct{})

			// 模拟 askCore 生命周期：发出终态帧后，在 close(events) 之前仍有收尾工作未完成
			// （用 <-releaseClose 屏障模拟 defer unlockAsk，不使用 sleep）。
			go func() {
				defer close(producerDone)
				terminal := service.ChatEvent{Type: terminalType, MessageID: 7}
				if terminalType == "error" {
					terminal = service.ChatEvent{Type: "error", Code: "LLM_001", Message: "mock stream failure"}
				}
				// probe 仅作会合探针：真实 service 终态后不再发业务帧，这里用第 2 次 unbuffered 发送
				// 精确判定 writeSSE 在收到终态帧后是「继续读通道」还是「提前退出」。
				probe := service.ChatEvent{Type: "delta", Content: "post-terminal-probe"}
				for _, ev := range []service.ChatEvent{terminal, probe} {
					select {
					case events <- ev:
					case <-stopProducer:
						return
					}
				}
				close(secondConsumed)
				select {
				case <-releaseClose:
					close(events)
				case <-stopProducer:
				}
			}()

			r := gin.New()
			sseReturned := make(chan struct{})
			r.POST("/sse", func(c *gin.Context) {
				writeSSE(c, events)
				close(sseReturned)
			})

			rec := httptest.NewRecorder()
			serveDone := make(chan struct{})
			go func() {
				defer close(serveDone)
				r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/sse", nil).WithContext(ctx))
			}()

			defer func() {
				close(stopProducer)
				cancel()
				<-producerDone
				<-serveDone
			}()

			select {
			case <-sseReturned:
				t.Fatalf("writeSSE 在事件通道尚未关闭时就返回了（收到 %s 即提前退出，服务端收尾/解锁未完成）", terminalType)
			case <-secondConsumed:
			}

			// 第二帧已被消费、通道仍开着（生产者尚未 close），此时 writeSSE 也不应已返回。
			select {
			case <-sseReturned:
				t.Fatal("writeSSE 在 events 仍打开时返回")
			default:
			}

			// 放行生产端收尾并关闭通道，writeSSE 应在通道关闭后退出。
			close(releaseClose)
			select {
			case <-sseReturned:
			case <-time.After(2 * time.Second):
				t.Fatal("events 关闭后 writeSSE 未退出")
			}

			require.Equal(t, http.StatusOK, rec.Code)
			assert.Equal(t, "text/event-stream", rec.Header().Get("Content-Type"))
			assert.Contains(t, rec.Body.String(), "event: "+terminalType)
			assert.Contains(t, rec.Body.String(), "post-terminal-probe")
		})
	}
}

// 移除终态帧提前返回后，客户端断开（ctx 取消）仍必须立即结束 SSE handler，不能悬挂。
func TestWriteSSEReturnsOnClientDisconnectWithoutClose(t *testing.T) {
	gin.SetMode(gin.TestMode)

	ctx, cancel := context.WithCancel(context.Background())
	events := make(chan service.ChatEvent) // 生产者迟迟不写也不关闭

	r := gin.New()
	r.POST("/sse", func(c *gin.Context) {
		writeSSE(c, events)
	})

	rec := httptest.NewRecorder()
	serveDone := make(chan struct{})
	go func() {
		defer close(serveDone)
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/sse", nil).WithContext(ctx))
	}()

	cancel()
	select {
	case <-serveDone:
	case <-time.After(2 * time.Second):
		t.Fatal("客户端 ctx 取消后 writeSSE 未退出")
	}
}
