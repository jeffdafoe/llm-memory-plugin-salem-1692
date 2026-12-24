package villagepeople

// The names of a new village: English New England, late 17th century. Left out on
// purpose:
//
//   - the names of our own villagers and of the travelers (sim.VisitorPersonas), who
//     come to every village. names_test.go checks both;
//   - surnames that the witch trials made known, on either side of the court;
//   - first names that are also a word people say by itself. "Mercy, what a day!" is
//     refused as speech to somebody who is not there (findVocativeAbsentees), so
//     Mercy, Faith, Charity, Comfort, Remember and Job are not here;
//   - surnames that are an everyday word, such as Cross or Page.

// foreignNames are for a character whose text says where he comes from. Without a
// surname of their own (a wife took her husband's), they get an English one. Only
// plain letters: the name of the account is made from the name.
var foreignNames = map[string]struct{ First, Last []string }{
	"Irish name":  {[]string{"Cornelius", "Dennis", "Maurice", "Terence"}, []string{"Barry", "Carty", "Healy", "Lynch"}},
	"Welsh name":  {[]string{"Evan", "Griffith", "Owen", "Rhys"}, []string{"Gwynn", "Meredith", "Powell", "Vaughan"}},
	"French name": {[]string{"Etienne", "Gabriel", "Jacques", "Pierre"}, []string{"Bonnet", "Chauvin", "Girard", "Moreau"}},
	"Dutch name":  {[]string{"Annetje", "Geertje", "Grietje", "Neeltje"}, nil},
}

var menNames = []string{
	"Abel", "Benjamin", "David", "Ebenezer", "Edward", "Eleazer",
	"Elisha", "Enoch", "Francis", "George", "Henry", "Isaac", "Israel", "Jacob",
	"Jonathan", "Joshua", "Jotham", "Matthew", "Micah", "Nehemiah", "Peter", "Richard",
	"Robert", "Samuel", "Seth", "Simon", "Stephen", "Thomas", "Timothy", "William", "Zebulon",
}

var womenNames = []string{
	"Abigail", "Agnes", "Alice", "Bethia", "Damaris", "Deborah", "Deliverance", "Dorcas", "Dorothy", "Esther",
	"Frances", "Hester", "Huldah", "Jane", "Jemima", "Joanna", "Judith", "Katherine", "Keziah", "Lydia",
	"Margaret", "Martha", "Mary", "Mehitable", "Miriam", "Naomi", "Phebe", "Priscilla", "Rachel", "Rebecca",
	"Sibyl", "Susanna", "Tabitha", "Temperance", "Thomasine", "Ursula",
}

var surnames = []string{
	"Ashby", "Barlow", "Bartlett", "Batchelder", "Blaisdell", "Chilton", "Clough", "Dudley", "Eastman", "Emery",
	"Farnum", "Fenner", "Fiske", "Gage", "Goodhue", "Greenleaf", "Hadley", "Haskell", "Hobbs", "Hoyt",
	"Kimball", "Knowlton", "Leach", "Lovett", "Marston", "Morrill", "Moulton", "Peabody", "Pickard", "Plummer",
	"Quimby", "Rolfe", "Safford", "Sawyer", "Stickney", "Thurlow", "Trask", "Tuttle", "Wadleigh", "Webber",
	"Whipple", "Woodbury",
}
