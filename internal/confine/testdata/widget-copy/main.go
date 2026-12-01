package main
import("encoding/json";"fmt";"os")
func main(){var a,b struct{Widgets []any};s,e:=os.ReadFile(os.Args[1]);if e!=nil{panic(e)};if e=json.Unmarshal(s,&a);e!=nil{panic(e)};s,e=os.ReadFile(os.Args[2]);if e!=nil{panic(e)};if e=json.Unmarshal(s,&b);e!=nil{panic(e)};if len(a.Widgets)!=len(b.Widgets){panic("capture differs")};fmt.Println(len(a.Widgets))}