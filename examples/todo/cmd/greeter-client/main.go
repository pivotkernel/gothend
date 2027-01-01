// grpc calls the template's Greeter example.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"time"

	pb "github.com/pivotkernel/gothend/examples/todo/proto/greeter/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	addr := flag.String("addr", "localhost:50051", "gRPC server address")
	name := flag.String("name", "World", "name to greet")
	flag.Parse()
	conn, err := grpc.NewClient(*addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res, err := pb.NewGreeterClient(conn).SayHello(ctx, &pb.SayHelloRequest{Name: *name})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(res.GetMessage())
}
