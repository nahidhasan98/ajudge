package toph

import (
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/nahidhasan98/ajudge/errorhandling"
	"github.com/nahidhasan98/ajudge/model"
)

// Search function for searching problem in Toph
func Search(sQuery string) []model.ProblemList {
	defer errorhandling.Recovery() //for panic() error Recovery

	//data that will be collected
	var problemList []model.ProblemList

	sQuery = url.QueryEscape(sQuery) //making a valid query like: leap year => leap+year
	apiURL := "https://toph.co/search?type=problems&q=" + sQuery
	response := GETRequest(apiURL)
	defer response.Body.Close()

	document, err := goquery.NewDocumentFromReader(response.Body)
	errorhandling.Check(err)

	//Toph search results are now rendered as <a class="minilist__item" href="/p/slug"><span class="fs-1">Name</span>...
	document.Find("a.minilist__item[href^='/p/']").Each(func(index int, item *goquery.Selection) {
		tempNum, _ := item.Attr("href") //Toph have no pNum. So we taking pLink (like:/p/copycat)
		tempNum = strings.TrimPrefix(tempNum, "/p/")
		tempName := strings.TrimSpace(item.Find("span.fs-1").First().Text())

		if tempNum == "" || tempName == "" {
			return
		}

		var temp model.ProblemList
		temp.OJ = "Toph"
		temp.PNum = tempNum
		temp.PName = tempName

		problemList = append(problemList, temp)
	})

	return problemList
}
