GOBIN ?= "$(HOME)/go/bin/"

gen:
	protoc \
    	-I=. \
     	--go_out=. \
      	--go_opt=paths=source_relative \
       	--go-vtproto_out=. \
        --plugin protoc-gen-go-vtproto=$(GOBIN)/protoc-gen-go-vtproto \
        --go-vtproto_opt=paths=source_relative,features=marshal+unmarshal+size \
	    proto/format.proto
