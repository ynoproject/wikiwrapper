package common

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"

	"cgt.name/pkg/go-mwclient"
	"cgt.name/pkg/go-mwclient/params"
	"github.com/antonholmquist/jason"
	"github.com/ynoproject/wikiwrapper/setup"
)

type GameParams struct {
	GameCode, Protag, ContinueKey string
}

func createClient() (client *mwclient.Client, err error) {
	client, err = mwclient.New("https://yume.wiki/api.php", "yumeWikiAPIBot")
	client.SetHTTPTimeout(60000000000)
	return client, err
}

func fetchAllResultsFromSmwQuery(smwQuery *SmwQuery) (results []*jason.Object, err error) {
	for smwQuery.Next() {
		result := smwQuery.Resp()
		fetchedResults, err := result.GetObjectArray("query", "results")

		if err != nil {
			return results, err
		}

		results = append(results, fetchedResults...)
	}

	if smwQuery.Err() != nil {
		return results, smwQuery.Err()
	}

	return results, err
}

func GetLocations(gameParams GameParams, wikiConfig setup.WikiConfig) (locations *Locations, err error) {
	game, ok := wikiConfig.Games[gameParams.GameCode]
	if !ok {
		return locations, errors.New("game not supported")
	}

	protagConditions := game.Protagonists
	hasMultipleProtags := len(protagConditions) > 0

	if !hasMultipleProtags && gameParams.Protag != "" {
		return locations, errors.New("game has only one protagonist")
	}

	if hasMultipleProtags && len(gameParams.Protag) == 0 {
		acceptedProtags := make([]string, 0, len(protagConditions))
		for protag := range protagConditions {
			acceptedProtags = append(acceptedProtags, protag)
		}
		locations = &Locations{
			Game:    gameParams.GameCode,
			Protags: acceptedProtags,
		}
		return locations, nil
	}

	var responseProtags []string
	if hasMultipleProtags && gameParams.Protag != "" {
		responseProtags = []string{gameParams.Protag}
	} else if !hasMultipleProtags {
		responseProtags = []string{}
	}

	locations = &Locations{
		Game:    gameParams.GameCode,
		Protags: responseProtags,
	}

	protagCondition := ""
	if hasMultipleProtags && gameParams.Protag != "" {
		protagCondition, ok = protagConditions[gameParams.Protag]

		if !ok {
			acceptedProtags := make([]string, 0, len(protagConditions))
			for protag := range protagConditions {
				acceptedProtags = append(acceptedProtags, protag)
			}
			return locations, fmt.Errorf("protagonist does not exist or is misspelled (accepted values are: %v)", acceptedProtags)
		}
	}

	client, err := createClient()
	if err != nil {
		return locations, err
	}

	conditions := []string{fmt.Sprintf("%s:+", game.Name), "Object type::location"}
	if protagCondition != "" {
		conditions = append(conditions, protagCondition)
	}
	printouts := []string{
		"Location title", "Has location image", "Header background color", "Header font color", "Has primary author",
		"Has contributing author", "Japanese name", "Has BGM", "Map IDs", "Has location map", "Version added",
		"Versions updated", "Version removed", "Version gaps"}

	askParams := []string{"limit=250"}
	if gameParams.ContinueKey != "" {
		askParams = append(askParams, fmt.Sprintf("offset=%s", gameParams.ContinueKey))
	}

	parameters := params.Values{
		"action":      "askargs",
		"conditions":  strings.Join(conditions, "|"),
		"printouts":   strings.Join(printouts, "|"),
		"parameters":  strings.Join(askParams, "|"),
		"format":      "json",
		"api_version": "3",
	}

	query, err := client.Get(parameters)
	if err != nil {
		return locations, err
	}

	continueKey, err := query.GetNumber("query-continue-offset")
	if err == nil {
		locations.ContinueKey = string(continueKey)
	}

	locationsToProcess, err := query.GetObjectArray("query", "results")
	if err != nil {
		return locations, err
	}

	for _, locationToProcess := range locationsToProcess {
		for _, value := range locationToProcess.Map() {
			value, err := value.Object()
			if err != nil {
				return locations, err
			}

			location, err := processLocation(game.Name, value)
			if errors.Is(err, errNoLocationTitle) {
				log.Print("SERVER", err.Error())
				continue
			}
			if err != nil {
				return locations, err
			}

			if gameParams.Protag != "" {
				location.Protags = []string{gameParams.Protag}
			}

			locations.Locations = append(locations.Locations, location)
		}
	}

	return locations, err
}

func GetConnections(gameParams GameParams, wikiConfig setup.WikiConfig) (connections *Connections, err error) {
	game, ok := wikiConfig.Games[gameParams.GameCode]
	if !ok {
		return connections, errors.New("game not supported")
	}

	protagConditions := game.Protagonists
	hasMultipleProtags := len(protagConditions) > 0

	if !hasMultipleProtags && gameParams.Protag != "" {
		return connections, errors.New("game has only one protagonist")
	}

	if hasMultipleProtags && len(gameParams.Protag) == 0 {
		acceptedProtags := make([]string, 0, len(protagConditions))
		for protag := range protagConditions {
			acceptedProtags = append(acceptedProtags, protag)
		}
		return connections, fmt.Errorf("game has multiple protagonists, please specify one (accepted values are: %v)", acceptedProtags)
	}

	connections = &Connections{
		Game: gameParams.GameCode,
	}

	protagCondition := ""
	if hasMultipleProtags && gameParams.Protag != "" {
		protagCondition, ok = protagConditions[gameParams.Protag]

		if !ok {
			acceptedProtags := make([]string, 0, len(protagConditions))
			for protag := range protagConditions {
				acceptedProtags = append(acceptedProtags, protag)
			}
			return connections, fmt.Errorf("protagonist does not exist or is misspelled (accepted values are: %v)", acceptedProtags)
		}
	}

	client, err := createClient()
	if err != nil {
		return connections, err
	}

	var askQuery strings.Builder
	fmt.Fprintf(&askQuery, "[[%s:+]][[Is subobject type::connection]]", game.Name)
	if protagCondition != "" {
		fmt.Fprintf(&askQuery, "[[Connection/Origin.%s]]", protagCondition)
	}
	printouts := []string{
		"Connection/Origin.Location title=Origin title", "Connection/Location.Location title=Destination title", "Connection/Attribute",
		"Connection/Unlock conditions", "Connection/Effects needed", "Connection/Season available", "Connection/Chance percentage",
		"Connection/Chance description", "Connection/Is removed"}
	for _, printout := range printouts {
		fmt.Fprintf(&askQuery, "|?%s", printout)
	}
	askQuery.WriteString("|limit=500")
	if gameParams.ContinueKey != "" {
		fmt.Fprintf(&askQuery, "|offset=%s", gameParams.ContinueKey)
	}

	// askargs cannot chain printouts
	parameters := params.Values{
		"action":      "ask",
		"query":       askQuery.String(),
		"format":      "json",
		"api_version": "3",
	}

	query, err := client.Get(parameters)
	if err != nil {
		return connections, err
	}

	continueKey, err := query.GetNumber("query-continue-offset")
	if err == nil {
		connections.ContinueKey = string(continueKey)
	}

	connectionsToProcess, err := query.GetObjectArray("query", "results")
	if err != nil {
		return connections, err
	}

	for _, connectionToProcess := range connectionsToProcess {
		for _, value := range connectionToProcess.Map() {
			value, err := value.Object()
			if err != nil {
				return connections, err
			}

			connection, err := processConnection(gameParams.GameCode, value)
			if err != nil {
				return connections, err
			}

			connections.Connections = append(connections.Connections, connection)
		}
	}

	return connections, err
}

func GetAuthors(gameCode string, wikiConfig setup.WikiConfig) (authors []*Author, err error) {
	game, ok := wikiConfig.Games[gameCode]
	if !ok {
		return authors, errors.New("game not supported")
	}

	client, err := createClient()
	if err != nil {
		return authors, err
	}

	conditions := fmt.Sprintf("-Has subobject::%s:Authors", game.Name)
	printouts := []string{"Author/Name", "Author/Original Name"}
	queryParams := []string{"sort=Author/Name", "order=asc", "limit=500"}

	parameters := params.Values{
		"conditions":  conditions,
		"printouts":   strings.Join(printouts, "|"),
		"parameters":  strings.Join(queryParams, "|"),
		"format":      "json",
		"api_version": "3",
	}

	results := NewSmwQuery(client, parameters)
	authorsToProcess, err := fetchAllResultsFromSmwQuery(results)
	if err != nil {
		return authors, err
	}

	for _, authorToProcess := range authorsToProcess {
		for _, value := range authorToProcess.Map() {
			value, err := value.Object()
			if err != nil {
				return authors, err
			}

			author, err := processAuthor(value)
			if err != nil {
				return authors, err
			}

			authors = append(authors, author)
		}
	}
	return authors, err
}

var ErrLocationAmbiguous = errors.New("location title matches several locations")

func GetMaps(gameCode string, locationTitle string, wikiConfig setup.WikiConfig) (locationMaps []*LocationMap, err error) {
	locationMaps = []*LocationMap{}
	game, ok := wikiConfig.Games[gameCode]
	if !ok {
		return locationMaps, errors.New("game not supported")
	}

	client, err := createClient()
	if err != nil {
		return locationMaps, err
	}

	parameters := params.Values{
		"action":      "askargs",
		"conditions":  fmt.Sprintf("%s:+|Location title::%s", game.Name, locationTitle),
		"printouts":   "Has location map",
		"parameters":  "limit=2",
		"format":      "json",
		"api_version": "3",
	}

	query, err := client.Get(parameters)
	if err != nil {
		return locationMaps, err
	}

	locationsToProcess, err := query.GetObjectArray("query", "results")
	if err != nil {
		return locationMaps, err
	}

	var locations []*jason.Object
	for _, locationToProcess := range locationsToProcess {
		for _, value := range locationToProcess.Map() {
			location, err := value.Object()
			if err != nil {
				return locationMaps, err
			}
			locations = append(locations, location)
		}
	}

	if len(locations) == 0 {
		return locationMaps, nil
	}
	if len(locations) > 1 {
		return locationMaps, ErrLocationAmbiguous
	}

	locationMapObjects, err := locations[0].GetObjectArray("printouts", "Has location map")
	if err != nil {
		log.Print("SERVER", "locationMaps", err.Error())
		return nil, err
	}

	return processLocationMaps(locationMapObjects)
}

func GetVendingMachines(gameCode string, wikiConfig setup.WikiConfig) (vendingMachines []*VendingMachine, err error) {
	vendingMachines = []*VendingMachine{}
	game, ok := wikiConfig.Games[gameCode]
	if !ok {
		return vendingMachines, errors.New("game not supported")
	}

	client, err := createClient()
	if err != nil {
		return vendingMachines, err
	}

	conditions := []string{fmt.Sprintf("-Has subobject::%s:Vending Machine", game.Name), "Vending Machine/Is implemented::true", "Vending Machine/Is accessible::true", "Vending Machine/Is secret::false"}
	printouts := []string{"Has image path", "Vending Machine/Map ID", "Vending Machine/Event ID"}
	queryParams := []string{"sort=Vending Machine/Location", "order=asc", "limit=500"}

	parameters := params.Values{
		"conditions":  strings.Join(conditions, "|"),
		"printouts":   strings.Join(printouts, "|"),
		"parameters":  strings.Join(queryParams, "|"),
		"format":      "json",
		"api_version": "3",
	}

	results := NewSmwQuery(client, parameters)
	vmsToProcess, err := fetchAllResultsFromSmwQuery(results)
	if err != nil {
		return vendingMachines, err
	}

	for _, vmToProcess := range vmsToProcess {
		for _, value := range vmToProcess.Map() {
			value, err := value.Object()
			if err != nil {
				return vendingMachines, err
			}

			vm, err := processVendingMachine(gameCode, value)
			if err != nil {
				return vendingMachines, err
			}

			vendingMachines = append(vendingMachines, vm)
		}
	}

	return vendingMachines, err
}

func GetImages(gameParams GameParams, wikiConfig setup.WikiConfig) (images *LocationImages, err error) {
	game, ok := wikiConfig.Games[gameParams.GameCode]
	if !ok {
		return images, errors.New("game not supported")
	}

	images = &LocationImages{
		Game: gameParams.GameCode,
	}

	queryParams := "limit=50"
	if gameParams.ContinueKey != "" {
		queryParams += "|offset=" + gameParams.ContinueKey
	}

	parameters := params.Values{
		"action":      "askargs",
		"conditions":  fmt.Sprintf("%s:+|Object type::location", game.Name),
		"printouts":   "Location title",
		"parameters":  queryParams,
		"format":      "json",
		"api_version": "3",
	}

	client, err := createClient()
	if err != nil {
		return images, err
	}

	query, err := client.Get(parameters)
	if err != nil {
		return images, err
	}

	continueKey, err := query.GetNumber("query-continue-offset")
	if err == nil {
		images.ContinueKey = string(continueKey)
	}

	locationsToProcess, err := query.GetObjectArray("query", "results")
	if err != nil {
		return images, err
	}

	for _, locationToProcess := range locationsToProcess {
		for pageTitle, value := range locationToProcess.Map() {
			// A subobject's images are embedded in its parent page.
			if strings.Contains(pageTitle, "#") {
				continue
			}

			location, err := value.Object()
			if err != nil {
				return images, err
			}

			title, err := locationTitle(location)
			if errors.Is(err, errNoLocationTitle) {
				log.Print("SERVER", err.Error())
				continue
			}
			if err != nil {
				return images, err
			}

			pageImage := &LocationImage{
				Title: title,
				Game:  gameParams.GameCode,
			}

			parameters := params.Values{
				"action":      "query",
				"format":      "json",
				"prop":        "imageinfo",
				"list":        "",
				"titles":      pageTitle,
				"generator":   "images",
				"iiprop":      "size|url",
				"iiurlwidth":  "320",
				"iiurlheight": "240",
				"gimlimit":    "max",
			}

			results, err := client.Get(parameters)
			if err != nil {
				return images, err
			}

			pageImagesToProcess, err := results.GetObjectArray("query", "pages")
			if err != nil {
				return images, err
			}

			for _, pageImageToProcess := range pageImagesToProcess {
				imageInfoToProcess, err := pageImageToProcess.GetObjectArray("imageinfo")
				if err != nil {
					continue
				}

				for _, imageInfo := range imageInfoToProcess {
					image := &Image{}
					url, err := imageInfo.GetString("url")
					if err != nil {
						return images, err
					}

					width, err := imageInfo.GetNumber("width")
					if err != nil {
						return images, err
					}

					height, err := imageInfo.GetNumber("height")
					if err != nil {
						return images, err
					}

					thumburl, err := imageInfo.GetString("thumburl")
					if err == nil {
						image.Url = thumburl
					} else {
						image.Url = url
					}

					thumbwidth, err := imageInfo.GetNumber("thumbwidth")
					if err == nil {
						image.Width = thumbwidth
					} else {
						image.Width = width
					}

					thumbheight, err := imageInfo.GetNumber("thumbheight")
					if err == nil {
						image.Height = thumbheight
					} else {
						image.Height = height
					}

					pageImage.Images = append(pageImage.Images, image)
				}
			}
			images.LocationImages = append(images.LocationImages, pageImage)
		}
	}
	return images, err
}

func processLocation(gameCode string, value *jason.Object) (location *Location, err error) {
	printouts, err := value.GetObject("printouts")
	if err != nil {
		return nil, err
	}

	title, err := locationTitle(value)
	if err != nil {
		return nil, err
	}

	location = &Location{
		Title:           title,
		Game:            gameCode,
		BGMs:            []*BGM{},
		LocationMaps:    []*LocationMap{},
		VersionsUpdated: []string{},
	}

	locationImage, err := printouts.GetStringArray("Has location image")
	if err != nil {
		log.Print("SERVER", "locationImage", err.Error())
		return nil, err
	}

	if len(locationImage) > 0 {
		location.LocationImage = locationImage[0]
	}

	headerBackgroundColor, err := printouts.GetStringArray("Header background color")
	if err != nil {
		log.Print("SERVER", "headerBackgroundColor", err.Error())
		return nil, err
	}

	if len(headerBackgroundColor) > 0 {
		location.BackgroundColor = headerBackgroundColor[0]
	}

	headerFontColor, err := printouts.GetStringArray("Header font color")
	if err != nil {
		log.Print("SERVER", "headerFontColor", err.Error())
		return nil, err
	}

	if len(headerFontColor) > 0 {
		location.FontColor = headerFontColor[0]
	}

	primaryAuthor, err := printouts.GetStringArray("Has primary author")
	if err != nil {
		log.Print("SERVER", "primaryAuthor", err.Error())
		return nil, err
	}

	if len(primaryAuthor) > 0 {
		location.PrimaryAuthor = strings.Join(primaryAuthor, ", ")
	}

	contributingAuthors, err := printouts.GetStringArray("Has contributing author")
	if err != nil {
		log.Print("SERVER", "contributingAuthors", err.Error())
		return nil, err
	}
	location.ContributingAuthors = contributingAuthors

	japaneseName, err := printouts.GetStringArray("Japanese name")
	if err != nil {
		log.Print("SERVER", "japaneseName", err.Error())
		return nil, err
	}

	if len(japaneseName) > 0 {
		location.OriginalName = japaneseName[0]
	}

	versionAdded, err := printouts.GetStringArray("Version added")
	if err != nil {
		log.Print("SERVER", "versionAdded", err.Error())
		return nil, err
	}

	if len(versionAdded) > 0 {
		location.VersionAdded = versionAdded[0]
	}

	versionsUpdated, err := printouts.GetStringArray("Versions updated")
	if err != nil {
		log.Print("SERVER", "versionUpdated", err.Error())
		return nil, err
	}

	location.VersionsUpdated = versionsUpdated

	versionRemoved, err := printouts.GetStringArray("Version removed")
	if err != nil {
		log.Print("SERVER", "versionRemoved", err.Error())
		return nil, err
	}

	if len(versionRemoved) > 0 {
		location.VersionRemoved = versionRemoved[0]
	}

	mapIdObjects, err := printouts.GetObjectArray("Map IDs")
	if err != nil {
		log.Print("SERVER", "mapIds", err.Error())
		return nil, err
	}

	mapIds, err := processMapIdInfo(mapIdObjects)
	if err != nil {
		log.Print(title)
		log.Print("SERVER", "mapIds", err.Error())
		return nil, err
	}

	location.MapIds = mapIds

	versionGaps, err := printouts.GetStringArray("Version gaps")
	if err != nil {
		log.Print("SERVER", "versionGaps", err.Error())
		return nil, err
	}

	location.VersionGaps = versionGaps

	bgmObjects, err := printouts.GetObjectArray("Has BGM")
	if err != nil {
		log.Print("SERVER", "bgms", err.Error())
		return nil, err
	}

	bgms, err := processBGMs(bgmObjects)
	if err != nil {
		log.Print("SERVER", "bgms", err.Error())
		return nil, err
	}

	if len(bgms) > 0 {
		location.BGMs = bgms
	}

	locationMapObjects, err := printouts.GetObjectArray("Has location map")
	if err != nil {
		log.Print("SERVER", "locationMaps", err.Error())
		return nil, err
	}

	locationMaps, err := processLocationMaps(locationMapObjects)
	if err != nil {
		log.Print("SERVER", "locationMaps", err.Error())
		return nil, err
	}

	if len(locationMaps) > 0 {
		location.LocationMaps = locationMaps
	}

	return location, err
}

func processMapIdInfo(mapIdObjects []*jason.Object) (mapIds []int, err error) {
	mapIds = []int{}
	for _, info := range mapIdObjects {
		var mapId json.Number
		outputMapId, err := info.GetNumberArray("Has map ID", "item")

		if err != nil {
			log.Print("SERVER", "mapId", err.Error())
			return mapIds, err
		}

		if len(outputMapId) > 0 {
			mapId = outputMapId[0]
		}

		data := mapId.String()

		if id, err := strconv.Atoi(data); err == nil {
			mapIds = append(mapIds, id)
		}
	}

	return mapIds, nil
}

func processBGMs(bgmObjects []*jason.Object) (bgms []*BGM, err error) {
	bgms = []*BGM{}
	for _, bgm := range bgmObjects {
		var bgmPath string
		var bgmTitle string
		var bgmLabel string
		path, err := bgm.GetStringArray("Has media path", "item")
		if err != nil {
			return bgms, err
		}

		if len(path) > 0 {
			bgmPath = path[0]
		}

		title, err := bgm.GetStringArray("BGM/Title", "item")
		if err != nil {
			return bgms, err
		}

		if len(title) > 0 {
			bgmTitle = title[0]
		}
		label, err := bgm.GetStringArray("BGM/Label", "item")
		if err != nil {
			return bgms, err
		}

		if len(label) > 0 {
			bgmLabel = label[0]
		}
		bgms = append(bgms, &BGM{
			Path:  bgmPath,
			Title: bgmTitle,
			Label: bgmLabel,
		})
	}
	return bgms, nil
}

func processLocationMaps(locationMapObjects []*jason.Object) (locationMaps []*LocationMap, err error) {
	locationMaps = []*LocationMap{}
	for _, locationMapObject := range locationMapObjects {
		var locationMapPath string
		var locationMapCaption string
		path, err := locationMapObject.GetStringArray("Has image path", "item")
		if err != nil {
			return locationMaps, err
		}
		if len(path) > 0 {
			locationMapPath = path[0]
		}

		caption, err := locationMapObject.GetStringArray("Location Map/Caption", "item")
		if err != nil {
			return locationMaps, err
		}
		if len(caption) > 0 {
			locationMapCaption = caption[0]
		}

		locationMaps = append(locationMaps, &LocationMap{
			Path:    locationMapPath,
			Caption: locationMapCaption,
		})
	}
	return locationMaps, nil
}

func processConnection(gameCode string, value *jason.Object) (connection *Connection, err error) {
	printouts, err := value.GetObject("printouts")

	if err != nil {
		return connection, err
	}

	originTitles, err := printouts.GetStringArray("Origin title")
	if err != nil {
		log.Print("SERVER", "origin", err.Error())
		return connection, err
	}

	destinationTitles, err := printouts.GetStringArray("Destination title")
	if err != nil {
		log.Print("SERVER", "destination", err.Error())
		return connection, err
	}

	attributes, err := printouts.GetStringArray("Connection/Attribute")
	if err != nil {
		log.Print("SERVER", "attributes", err.Error())
		return connection, err
	}

	unlockConditions, err := printouts.GetStringArray("Connection/Unlock conditions")
	if err != nil {
		log.Print("SERVER", "unlockConditions", err.Error())
		return connection, err
	}

	effectsNeeded, err := printouts.GetStringArray("Connection/Effects needed")
	if err != nil {
		log.Print("SERVER", "effectsNeeded", err.Error())
		return connection, err
	}

	seasonAvailable, err := printouts.GetStringArray("Connection/Season available")
	if err != nil {
		log.Print("SERVER", "seasonAvailable", err.Error())
		return connection, err
	}

	chancePercentage, err := printouts.GetStringArray("Connection/Chance percentage")
	if err != nil {
		log.Print("SERVER", "chancePercentage", err.Error())
		return connection, err
	}

	chanceDescription, err := printouts.GetStringArray("Connection/Chance description")
	if err != nil {
		log.Print("SERVER", "chanceDescription", err.Error())
		return connection, err
	}

	isRemoved, err := printouts.GetStringArray("Connection/Is removed")
	if err != nil {
		log.Print("SERVER", "isRemoved", err.Error())
		return connection, err
	}

	connection = &Connection{
		Game:        gameCode,
		Origin:      firstOrEmpty(originTitles),
		Destination: firstOrEmpty(destinationTitles),
		Attributes:  attributes,
	}

	if len(isRemoved) > 0 && isRemoved[0] == "t" {
		connection.IsRemoved = true
	}

	if len(unlockConditions) > 0 {
		connection.UnlockConditions = unlockConditions[0]
	}

	if len(effectsNeeded) > 0 {
		connection.EffectsNeeded = effectsNeeded
	}

	if len(seasonAvailable) > 0 {
		connection.SeasonAvailable = seasonAvailable[0]
	}

	if len(chancePercentage) > 0 {
		connection.ChancePercentage = chancePercentage[0]
	}

	if len(chanceDescription) > 0 {
		connection.ChanceDescription = chanceDescription[0]
	}

	return connection, err
}

func processAuthor(value *jason.Object) (author *Author, err error) {
	author = &Author{}
	printouts, err := value.GetObject("printouts")
	if err != nil {
		return nil, err
	}

	authorName, err := printouts.GetStringArray("Author/Name")
	if err != nil {
		log.Print("SERVER", "authorName", err.Error())
		return nil, err
	}

	if len(authorName) > 0 {
		author.Name = authorName[0]
	}

	originalNameObject, err := printouts.GetObjectArray("Author/Original Name")
	if err != nil {
		log.Print("SERVER", "originalNameObject", err.Error())
		return nil, err
	}

	if len(originalNameObject) > 0 {
		originalName, err := originalNameObject[0].GetStringArray("Text", "item")

		if err != nil {
			log.Print("SERVER", "originalName", err.Error())
			return nil, err
		}

		if len(originalName) > 0 {
			author.OriginalName = originalName[0]
		}
	}

	return author, err
}

func processVendingMachine(gameCode string, value *jason.Object) (vendingMachine *VendingMachine, err error) {
	vendingMachine = &VendingMachine{
		Game: gameCode,
	}
	printouts, err := value.GetObject("printouts")
	if err != nil {
		return nil, err
	}

	path, err := printouts.GetStringArray("Has image path")
	if err != nil {
		log.Print("SERVER", "path", err.Error())
		return nil, err
	}
	if len(path) > 0 {
		vendingMachine.Path = path[0]
	}

	mapId, err := printouts.GetStringArray("Vending Machine/Map ID")
	if err != nil {
		log.Print("SERVER", "mapId", err.Error())
		return nil, err
	}

	if len(mapId) > 0 {
		vendingMachine.MapId = mapId[0]
	}

	eventIds, err := printouts.GetStringArray("Vending Machine/Event ID")
	if err != nil {
		log.Print("SERVER", "eventIds", err.Error())
		return nil, err
	}

	if len(eventIds) > 0 {
		vendingMachine.EventIds = eventIds
	}

	return vendingMachine, err
}

func firstOrEmpty(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

var errNoLocationTitle = errors.New("no Location title")

func locationTitle(location *jason.Object) (string, error) {
	fulltext, err := location.GetString("fulltext")
	if err != nil {
		return "", err
	}

	titles, err := location.GetStringArray("printouts", "Location title")
	if err != nil {
		return "", err
	}
	if len(titles) == 0 {
		return "", fmt.Errorf("%s: %w", fulltext, errNoLocationTitle)
	}
	return titles[0], nil
}
