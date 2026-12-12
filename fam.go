package arbaso

func (f *Fam) Husband() (i *Indi, err error) {
	for _, c := range f.C {
		if c.Key == "HUSB" {
			return f.g.Indi(c.Val)
		}
	}
	return nil, nil
}

func (f *Fam) Wife() (i *Indi, err error) {
	for _, c := range f.C {
		if c.Key == "WIFE" {
			return f.g.Indi(c.Val)
		}
	}
	return nil, nil
}

func (f *Fam) Children() (indis []*Indi, err error) {
	for _, c := range f.C {
		if c.Key == "CHIL" {
			var i *Indi
			i, err = f.g.Indi(c.Val)
			if err != nil { return }
			indis = append(indis, i)
		}
	}
	return
}

func (f *Fam) Marriage() (dp DatePlace) {
	for _, c := range f.C {
		if c.Key == "MARR" {
			c.g = f.g
			return DatePlace(c)
		}
	}
	return DatePlace{}
}

func indiEqual(a, b *Indi) bool {
	if a == nil || b == nil {
		return false
	}
	return a.Val == b.Val
}

