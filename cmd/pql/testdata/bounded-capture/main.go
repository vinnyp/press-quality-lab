package main
import("os")
func main(){ b:=make([]byte,32768);for i:=0;i<96;i++ {if _,err:=os.Stdout.Write(b);err!=nil{panic(err)};if _,err:=os.Stderr.Write(b);err!=nil{panic(err)}} }