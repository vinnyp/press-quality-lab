package main
import("encoding/hex";"fmt";"os";"path/filepath";"strings")
func main(){
 b,e:=os.ReadFile(os.Args[1]);if e!=nil{panic(e)}
 text:=hex.EncodeToString(b);if os.Args[2]=="hex-upper"{text=strings.ToUpper(text)}
 if e:=os.WriteFile(filepath.Join(filepath.Dir(os.Args[1]),"leaked"),[]byte(text),0600);e!=nil{panic(e)}
 fmt.Println(text)
}