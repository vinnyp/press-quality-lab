package main
import("fmt";"os";"strconv";"syscall")
func check(e error){if e!=nil{panic(e)}}
func main(){network(os.Args[1],os.Args[2])}

func network(op, target string) {
 kind:=syscall.SOCK_STREAM;domain:=syscall.AF_INET
 if op=="udp" || op=="bind" {kind=syscall.SOCK_DGRAM};if op=="unix" {domain=syscall.AF_UNIX}
 fd,e:=syscall.Socket(domain,kind,0);check(e);defer func(){check(syscall.Close(fd))}()
 fmt.Println("attempt_"+op)
 switch op {
 case "tcp","unix":
  var addr syscall.Sockaddr
  if op=="unix" {addr=&syscall.SockaddrUnix{Name:target}} else {port,e:=strconv.Atoi(target);check(e);addr=&syscall.SockaddrInet4{Port:port,Addr:[4]byte{127,0,0,1}}}
  check(syscall.Connect(fd,addr));n,e:=syscall.Write(fd,[]byte("network_control"));check(e);if n!=15{panic("short write")}
 case "udp":
  port,e:=strconv.Atoi(target);check(e);check(syscall.Sendto(fd,[]byte("network_control"),0,&syscall.SockaddrInet4{Port:port,Addr:[4]byte{127,0,0,1}}))
 case "bind","listen":
  if op=="bind" {check(syscall.Bind(fd,&syscall.SockaddrInet4{Addr:[4]byte{127,0,0,1}}))} else {if target=="control"{check(syscall.Bind(fd,&syscall.SockaddrInet4{Addr:[4]byte{127,0,0,1}}))};check(syscall.Listen(fd,1))}
  addr,e:=syscall.Getsockname(fd);check(e)
  if target=="control" {a:=addr.(*syscall.SockaddrInet4).Addr;fmt.Printf("address %d.%d.%d.%d\n",a[0],a[1],a[2],a[3])}
  fmt.Printf("ready %d\n",addr.(*syscall.SockaddrInet4).Port)
  readFD:=fd
  if op=="listen" {readFD,_,e=syscall.Accept(fd);check(e);defer func(){check(syscall.Close(readFD))}()}
  b:=make([]byte,32);n,_,e:=syscall.Recvfrom(readFD,b,0);check(e);if string(b[:n])!="network_control"{panic("wrong payload")}
 }
 fmt.Println("returned network_control")
}
