package testdata

func Labeled() {
	outer:
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			if j == 1 { continue outer }
			if i == 2 { break    outer }
		}
	}

sel:
	for {
		select {
		case <-make(chan int):
			continue sel
		default:
			break sel
		}
	}

sw:
	for {
		switch 1 {
		case 1:
			break sw
		}
	}
}
