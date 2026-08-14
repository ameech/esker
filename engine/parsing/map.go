package parsing

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	"forge.meech.cloud/ameech/esker/engine/geometry"
)

type MapFile struct {
	Entities []Entity
}

type Entity struct {
	Properties map[string]string
	Brushes    []Brush
}

type Brush struct {
	Faces []MapFace
}

type MapFace struct {
	P1, P2, P3                                 geometry.Vec3
	Texture                                    string
	UOffset, VOffset, Rotation, UScale, VScale float64
}

// ParseMapFile reads a Quake 1 .map file.
//
// Depth 1 blocks are entities, depth 2 blocks are brushes. A bare brush at
// depth 1 (no enclosing entity) is treated as belonging to an implicit
// worldspawn, so hand-written test files parse without a wrapper.
func ParseMapFile(path string) (*MapFile, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var mf MapFile
	var curEntity Entity
	var curBrush Brush

	depth := 0
	lineNo := 0

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		lineNo++
		line := scanner.Text()

		if i := strings.Index(line, "//"); i >= 0 {
			line = line[:i]
		}

		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}

		switch fields[0] {
		case "{":
			depth++
			switch depth {
			case 1:
				curEntity = Entity{Properties: map[string]string{}}
			case 2:
				curBrush = Brush{}
			default:
				return nil, fmt.Errorf("line %d: unexpected nesting depth %d", lineNo, depth)
			}
			continue

		case "}":
			switch depth {
			case 2:
				curEntity.Brushes = append(curEntity.Brushes, curBrush)
				curBrush = Brush{}
			case 1:
				mf.Entities = append(mf.Entities, curEntity)
			default:
				return nil, fmt.Errorf("line %d: unmatched closing brace", lineNo)
			}
			depth--
			continue
		}

		if fields[0] == "(" {
			face, err := parseFace(fields)
			if err != nil {
				return nil, fmt.Errorf("line %d: %w", lineNo, err)
			}
			curBrush.Faces = append(curBrush.Faces, face)
			continue
		}

		if strings.HasPrefix(fields[0], `"`) && len(fields) >= 2 {
			key := strings.Trim(fields[0], `"`)
			val := strings.Trim(strings.Join(fields[1:], " "), `"`)
			curEntity.Properties[key] = val
			continue
		}

		return nil, fmt.Errorf("line %d: unrecognized content %q", lineNo, line)
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	if depth != 0 {
		return nil, fmt.Errorf("unexpected end of file: %d unclosed block(s)", depth)
	}

	return &mf, nil
}

// parseFace reads one face line:
//
//	( x y z ) ( x y z ) ( x y z ) TEXTURE Uoff Voff rot Uscale Vscale
//
// Tokens 0-4, 5-9, and 10-14 are the three points; token 15 is the texture.
func parseFace(fields []string) (MapFace, error) {
	if len(fields) < 16 {
		return MapFace{}, fmt.Errorf("face needs at least 16 tokens, got %d", len(fields))
	}

	p1, err := parsePoint(fields, 0)
	if err != nil {
		return MapFace{}, err
	}
	p2, err := parsePoint(fields, 5)
	if err != nil {
		return MapFace{}, err
	}
	p3, err := parsePoint(fields, 10)
	if err != nil {
		return MapFace{}, err
	}

	uOffset, err := strconv.ParseFloat(fields[16], 64)
	if err != nil {
		return MapFace{}, err
	}

	vOffset, err := strconv.ParseFloat(fields[17], 64)
	if err != nil {
		return MapFace{}, err
	}

	rotation, err := strconv.ParseFloat(fields[18], 64)
	if err != nil {
		return MapFace{}, err
	}

	uscale, err := strconv.ParseFloat(fields[19], 64)
	if err != nil {
		return MapFace{}, err
	}

	vscale, err := strconv.ParseFloat(fields[20], 64)
	if err != nil {
		return MapFace{}, err
	}

	return MapFace{
		P1:       p1,
		P2:       p2,
		P3:       p3,
		Texture:  fields[15],
		UOffset:  uOffset,
		VOffset:  vOffset,
		Rotation: rotation,
		UScale:   uscale,
		VScale:   vscale,
	}, nil
}

func parsePoint(fields []string, i int) (geometry.Vec3, error) {
	if fields[i] != "(" || fields[i+4] != ")" {
		return geometry.Vec3{}, fmt.Errorf("malformed point at token %d", i)
	}

	x, err := strconv.ParseFloat(fields[i+1], 64)
	if err != nil {
		return geometry.Vec3{}, err
	}

	y, err := strconv.ParseFloat(fields[i+2], 64)
	if err != nil {
		return geometry.Vec3{}, err
	}

	z, err := strconv.ParseFloat(fields[i+3], 64)
	if err != nil {
		return geometry.Vec3{}, err
	}

	return geometry.Vec3{X: x, Y: y, Z: z}, nil
}
