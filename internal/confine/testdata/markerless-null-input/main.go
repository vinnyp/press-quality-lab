package main
import("fmt";"syscall")
func main(){var s syscall.Stat_t;if e:=syscall.Fstat(0,&s);e!=nil{panic(e)};var n syscall.Stat_t;if e:=syscall.Stat("/dev/null",&n);e!=nil{panic(e)};b:=make([]byte,1);count,e:=syscall.Read(0,b);if e!=nil{panic(e)};fmt.Printf("null=%t bytes=%d\n",s.Mode==n.Mode&&s.Rdev==n.Rdev,count)}