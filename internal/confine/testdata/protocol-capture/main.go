package main
import("os";"strconv")
func main(){n,e:=strconv.Atoi(os.Args[1]);if e!=nil{panic(e)};b:=make([]byte,n);for i:=range b{b[i]='x'};if _,e:=os.Stderr.Write(b);e!=nil{panic(e)}}