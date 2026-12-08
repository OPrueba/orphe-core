module oprueba.com/orphe-core/examples/router-remote-admin

go 1.24

require (
	github.com/gorilla/websocket v1.5.3
	golang.org/x/crypto v0.36.0
	oprueba.com/orphe-core v0.0.0
)

require golang.org/x/sys v0.31.0 // indirect

replace oprueba.com/orphe-core => ../..
