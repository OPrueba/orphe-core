package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"golang.org/x/crypto/ssh"
)

var wsUpgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

type wsClientMsg struct {
	Type     string `json:"type"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
	Data     string `json:"data,omitempty"`
	Cols     int    `json:"cols,omitempty"`
	Rows     int    `json:"rows,omitempty"`
}

type wsServerMsg struct {
	Type string `json:"type"`
	Data string `json:"data,omitempty"`
}

func (a *consoleApp) handleSSHWS(w http.ResponseWriter, r *http.Request) {
	_, _, sshAddr := a.getForwardState()
	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("[ssh-ws] upgrade failed: %v", err)
		return
	}
	defer conn.Close()

	var writeMu sync.Mutex
	sendJSON := func(msgType, data string) {
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		_ = conn.WriteJSON(wsServerMsg{Type: msgType, Data: data})
	}

	if sshAddr == "" {
		sendJSON("error", "尚未與 ASUS Router 配對，請先完成 Orphe-Core 配對。")
		return
	}

	// Expect first WebSocket frame to carry SSH login credentials (never passed in URL).
	_ = conn.SetReadDeadline(time.Now().Add(30 * time.Second))
	var authMsg wsClientMsg
	if err := conn.ReadJSON(&authMsg); err != nil {
		sendJSON("error", "讀取登入資訊失敗: "+err.Error())
		return
	}
	_ = conn.SetReadDeadline(time.Time{})

	if authMsg.Type != "auth" || authMsg.Username == "" {
		sendJSON("error", "請輸入有效的登入帳號與密碼。")
		return
	}
	cols := authMsg.Cols
	rows := authMsg.Rows
	if cols <= 0 {
		cols = 100
	}
	if rows <= 0 {
		rows = 30
	}

	sendJSON("status", fmt.Sprintf("正在透過 Orphe-Core P2P 通道連線至 ASUS Router SSH (%s)...", authMsg.Username))

	sshConfig := &ssh.ClientConfig{
		User: authMsg.Username,
		Auth: []ssh.AuthMethod{
			ssh.Password(authMsg.Password),
			ssh.KeyboardInteractive(func(user, instruction string, questions []string, echos []bool) ([]string, error) {
				answers := make([]string, len(questions))
				for i := range questions {
					answers[i] = authMsg.Password
				}
				return answers, nil
			}),
		},
		// Peer identity is already cryptographically authenticated at the Orphe-Core libp2p layer.
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         20 * time.Second,
	}

	sshClient, err := ssh.Dial("tcp", sshAddr, sshConfig)
	if err != nil {
		sendJSON("error", "SSH 登入失敗: "+err.Error())
		return
	}
	defer sshClient.Close()

	session, err := sshClient.NewSession()
	if err != nil {
		sendJSON("error", "建立 SSH Session 失敗: "+err.Error())
		return
	}
	defer session.Close()

	modes := ssh.TerminalModes{
		ssh.ECHO:          1,
		ssh.TTY_OP_ISPEED: 14400,
		ssh.TTY_OP_OSPEED: 14400,
	}
	if err := session.RequestPty("xterm-256color", rows, cols, modes); err != nil {
		sendJSON("error", "請求 PTY 終端機失敗: "+err.Error())
		return
	}

	stdinPipe, err := session.StdinPipe()
	if err != nil {
		sendJSON("error", "取得 stdin 失敗: "+err.Error())
		return
	}
	stdoutPipe, err := session.StdoutPipe()
	if err != nil {
		sendJSON("error", "取得 stdout 失敗: "+err.Error())
		return
	}
	stderrPipe, err := session.StderrPipe()
	if err != nil {
		sendJSON("error", "取得 stderr 失敗: "+err.Error())
		return
	}

	if err := session.Shell(); err != nil {
		sendJSON("error", "啟動遠端 Shell 失敗: "+err.Error())
		return
	}

	sendJSON("connected", fmt.Sprintf("已登入 ASUS Router (%s)", authMsg.Username))

	done := make(chan struct{})
	var closeOnce sync.Once
	finish := func() {
		closeOnce.Do(func() {
			close(done)
		})
	}

	streamOut := func(r io.Reader) {
		buf := make([]byte, 4096)
		for {
			n, err := r.Read(buf)
			if n > 0 {
				sendJSON("output", string(buf[:n]))
			}
			if err != nil {
				finish()
				return
			}
		}
	}

	go streamOut(stdoutPipe)
	go streamOut(stderrPipe)

	go func() {
		defer finish()
		for {
			_, raw, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var msg wsClientMsg
			if err := json.Unmarshal(raw, &msg); err != nil {
				continue
			}
			switch msg.Type {
			case "input":
				if _, err := io.WriteString(stdinPipe, msg.Data); err != nil {
					return
				}
			case "resize":
				if msg.Cols > 0 && msg.Rows > 0 {
					_ = session.WindowChange(msg.Rows, msg.Cols)
				}
			}
		}
	}()

	<-done
	_ = stdinPipe.Close()
	sendJSON("closed", "SSH 連線已結束")
}
